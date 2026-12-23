// Copyright (C) 2026 The OpenEverest Contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package generate

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	common "github.com/openeverest/openeverest/v2/api/common/v1alpha1"
)

const identityVersionsYAML = `
componentTypes:
  mongod:
    versions:
      - version: "8.0.12-4"
        image: percona/psmdb:8.0.12-4
`

// writeIdentityDefinition writes a definition directory with the given
// provider.yaml and files, keyed by their path in the directory.
func writeIdentityDefinition(t *testing.T, providerYAML string, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "provider.yaml"), []byte(providerYAML), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "versions.yaml"), []byte(identityVersionsYAML), 0o600))
	for name, data := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, data, 0o600))
	}
	return dir
}

// pngImage encodes a w by h PNG. With noise, its pixels are random, so it
// does not compress.
func pngImage(t *testing.T, w, h int, noise bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewPCG(1, 2))
	for y := range h {
		for x := range w {
			c := color.NRGBA{R: 0x33, G: 0x66, B: 0x99, A: 0xff}
			if noise {
				c = color.NRGBA{R: uint8(r.Uint32()), G: uint8(r.Uint32()), B: uint8(r.Uint32()), A: 0xff}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

// webpHeader returns the RIFF container and VP8L header of a lossless w by h
// WebP: enough to read its dimensions, which is all generate decodes.
func webpHeader(w, h int) []byte {
	bits := uint32(w-1) | uint32(h-1)<<14
	vp8l := []byte{0x2f, byte(bits), byte(bits >> 8), byte(bits >> 16), byte(bits >> 24), 0} // padded to an even length
	var chunk bytes.Buffer
	chunk.WriteString("VP8L")
	_ = binary.Write(&chunk, binary.LittleEndian, uint32(len(vp8l)-1))
	chunk.Write(vp8l)
	var riff bytes.Buffer
	riff.WriteString("RIFF")
	_ = binary.Write(&riff, binary.LittleEndian, uint32(4+chunk.Len()))
	riff.WriteString("WEBP")
	riff.Write(chunk.Bytes())
	return riff.Bytes()
}

func TestAssembleCopiesIdentity(t *testing.T) {
	t.Parallel()

	icon := pngImage(t, 32, 32, false)
	cfg, err := Assemble(writeIdentityDefinition(t, `
name: test-provider
displayName: Test Provider
description: A provider for tests.
vendor: The OpenEverest Contributors
icon: assets/icon.png
components:
  engine:
    type: mongod
`, map[string][]byte{"assets/icon.png": icon}))
	require.NoError(t, err)

	spec := buildSpecMap(cfg, nil, nil, nil)
	assert.Equal(t, "Test Provider", spec["displayName"])
	assert.Equal(t, "A provider for tests.", spec["description"])
	assert.Equal(t, "The OpenEverest Contributors", spec["vendor"])
	assert.Equal(t, common.IconDataPNGPrefix+base64.StdEncoding.EncodeToString(icon), spec["iconData"])
}

func TestAssembleEncodesWebPIcon(t *testing.T) {
	t.Parallel()

	icon := webpHeader(64, 64)
	cfg, err := Assemble(writeIdentityDefinition(t, `
name: test-provider
icon: icon.webp
components:
  engine:
    type: mongod
`, map[string][]byte{"icon.webp": icon}))
	require.NoError(t, err)

	spec := buildSpecMap(cfg, nil, nil, nil)
	assert.Equal(t, common.IconDataWebPPrefix+base64.StdEncoding.EncodeToString(icon), spec["iconData"])
}

func TestAssembleResolvesIconAgainstDefinitionDirectory(t *testing.T) {
	t.Parallel()

	// An icon outside definition/, such as one at the repository root.
	root := t.TempDir()
	defDir := filepath.Join(root, "definition")
	require.NoError(t, os.MkdirAll(defDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(defDir, "provider.yaml"), []byte("name: test-provider\nicon: ../icon.png\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(defDir, "versions.yaml"), []byte(identityVersionsYAML), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "icon.png"), pngImage(t, 16, 16, false), 0o600))

	cfg, err := Assemble(defDir)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(cfg.Identity.IconData), common.IconDataPNGPrefix))
}

func TestAssembleLeavesAbsentIdentityAbsent(t *testing.T) {
	t.Parallel()

	cfg, err := Assemble(writeIdentityDefinition(t, "name: test-provider\n", nil))
	require.NoError(t, err)

	spec := buildSpecMap(cfg, nil, nil, nil)
	for _, key := range []string{"displayName", "description", "vendor", "iconData"} {
		assert.NotContains(t, spec, key)
	}
}

func TestAssembleRejectsBadIdentity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		provider string
		files    map[string][]byte
		wantErr  []string
	}{
		{
			name:     "non-square PNG",
			provider: "icon: icon.png",
			files:    map[string][]byte{"icon.png": pngImage(t, 32, 16, false)},
			wantErr:  []string{"icon.png", "32x16 pixels, but must be square"},
		},
		{
			name:     "non-square WebP",
			provider: "icon: icon.webp",
			files:    map[string][]byte{"icon.webp": webpHeader(64, 48)},
			wantErr:  []string{"icon.webp", "64x48 pixels, but must be square"},
		},
		{
			name:     "too large",
			provider: "icon: icon.png",
			files:    map[string][]byte{"icon.png": pngImage(t, 128, 128, true)},
			wantErr:  []string{"icon.png", "icon is larger than 16384 bytes", "generate does not resize icons"},
		},
		{
			name:     "SVG",
			provider: "icon: icon.svg",
			files:    map[string][]byte{"icon.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"/>`)},
			wantErr:  []string{"icon.svg", "icon is not a PNG or WebP image", "SVG is not accepted"},
		},
		{
			name:     "PNG signature without a valid header",
			provider: "icon: icon.png",
			files:    map[string][]byte{"icon.png": []byte("\x89PNG\r\n\x1a\nnot really")},
			wantErr:  []string{"icon.png", "reading its dimensions"},
		},
		{
			name:     "missing file",
			provider: "icon: missing.png",
			wantErr:  []string{"missing.png", "no such file or directory"},
		},
		{
			name:     "absolute path",
			provider: "icon: /etc/icon.png",
			wantErr:  []string{"icon /etc/icon.png: must be a path relative to the definition directory"},
		},
		{
			name:     "icon not a string",
			provider: "icon: [icon.png]",
			wantErr:  []string{"icon must be a string"},
		},
		{
			name:     "displayName too long",
			provider: "displayName: " + strings.Repeat("x", 64),
			wantErr:  []string{"displayName is 64 characters long; the Provider accepts at most 63"},
		},
		{
			name:     "description too long",
			provider: "description: " + strings.Repeat("x", 1025),
			wantErr:  []string{"description is 1025 characters long; the Provider accepts at most 1024"},
		},
		{
			name:     "vendor not a string",
			provider: "vendor: 42",
			wantErr:  []string{"vendor must be a string"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Assemble(writeIdentityDefinition(t, "name: test-provider\n"+tt.provider+"\n", tt.files))
			require.Error(t, err)
			assert.Contains(t, err.Error(), "invalid provider.yaml")
			for _, want := range tt.wantErr {
				assert.Contains(t, err.Error(), want)
			}
		})
	}
}
