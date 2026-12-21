// Copyright 2023 Woodpecker Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
)

func newCustomFileRouter() *gin.Engine {
	e := gin.New()
	e.GET("/assets/*filepath", handleCustomFilesAndAssets(nil))
	return e
}

func Test_custom_file_returns_OK_and_empty_content_and_fitting_mimetype(t *testing.T) {
	gin.SetMode(gin.TestMode)

	origJS := server.Config.Server.CustomJsFile
	origCSS := server.Config.Server.CustomCSSFile
	t.Cleanup(func() {
		server.Config.Server.CustomJsFile = origJS
		server.Config.Server.CustomCSSFile = origCSS
	})
	server.Config.Server.CustomJsFile = ""
	server.Config.Server.CustomCSSFile = ""

	filesToTest := []struct {
		fileURL       string
		shortMimetype string
	}{
		{
			fileURL:       "/assets/custom.js",
			shortMimetype: "javascript", // using just the short version, since it depends on the go runtime/version
		},
		{
			fileURL:       "/assets/custom.css",
			shortMimetype: "css", // using just the short version, since it depends on the go runtime/version
		},
	}

	router := newCustomFileRouter()
	for _, f := range filesToTest {
		t.Run(f.fileURL, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodGet, f.fileURL, nil)
			request.RequestURI = f.fileURL // additional required for mocking
			require.NoError(t, err)

			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, request)

			assert.Equal(t, 200, rr.Code)
			assert.Equal(t, []byte(nil), rr.Body.Bytes())
			assert.Contains(t, rr.Header().Get("Content-Type"), f.shortMimetype)
		})
	}
}

func Test_custom_file_return_actual_content(t *testing.T) {
	gin.SetMode(gin.TestMode)

	origJS := server.Config.Server.CustomJsFile
	origCSS := server.Config.Server.CustomCSSFile
	t.Cleanup(func() {
		server.Config.Server.CustomJsFile = origJS
		server.Config.Server.CustomCSSFile = origCSS
	})

	tempPath := filepath.Join(t.TempDir(), "data.txt")
	require.NoError(t, os.WriteFile(tempPath, []byte("EXPECTED-DATA"), 0o600))

	server.Config.Server.CustomJsFile = tempPath
	server.Config.Server.CustomCSSFile = tempPath

	customRequestedFilesToTest := []string{
		"/assets/custom.js",
		"/assets/custom.css",
	}

	router := newCustomFileRouter()
	for _, f := range customRequestedFilesToTest {
		t.Run(f, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodGet, f, nil)
			request.RequestURI = f // additional required for mocking
			require.NoError(t, err)

			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, request)

			assert.Equal(t, 200, rr.Code)
			assert.Equal(t, []byte("EXPECTED-DATA"), rr.Body.Bytes())
		})
	}
}

func Test_fileMimeType(t *testing.T) {
	tests := []struct {
		path   string
		mime   string
		binary bool
	}{
		{"/assets/index.js", "text/javascript", false},
		{"/assets/index.css", "text/css", false},
		{"/favicons/favicon-light-default.svg", "image/svg+xml", false},
		{"/favicons/favicon.png", "image/png", true},
		{"/fonts/Asap-Variable.woff2", "font/woff2", true},
		{"/fonts/font.woff", "font/woff", true},
		{"/fonts/font.ttf", "font/ttf", true},
		{"/fonts/Asap-LICENSE.txt", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			mime, binary := fileMimeType(tt.path)
			assert.Equal(t, tt.mime, mime)
			assert.Equal(t, tt.binary, binary)
		})
	}
}
