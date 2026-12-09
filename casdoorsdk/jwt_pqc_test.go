// Copyright 2026 The Casdoor Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package casdoorsdk

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type pqcVector struct {
	Alg         string `json:"alg"`
	Certificate string `json:"certificate"`
	AccessToken string `json:"accessToken"`
	IdToken     string `json:"idToken"`
	Tampered    string `json:"tampered"`
}

type pqcVectors struct {
	Vectors                      []pqcVector `json:"vectors"`
	OtherMlDsa44Certificate      string      `json:"otherMlDsa44Certificate"`
	OtherMlDsa65Es256Certificate string      `json:"otherMlDsa65Es256Certificate"`
}

func TestParseJwtTokenPqc(t *testing.T) {
	data, err := os.ReadFile("testdata/pqc_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors pqcVectors
	if err = json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors.Vectors) != 8 {
		t.Fatalf("expected 8 vectors, got %d", len(vectors.Vectors))
	}

	others := map[string]string{
		"ML-DSA-44":       vectors.OtherMlDsa44Certificate,
		"ML-DSA-65-ES256": vectors.OtherMlDsa65Es256Certificate,
	}

	for _, v := range vectors.Vectors {
		t.Run(v.Alg, func(t *testing.T) {
			client := NewClient("http://localhost:8000", "", "", v.Certificate, "", "")
			for name, token := range map[string]string{"accessToken": v.AccessToken, "idToken": v.IdToken} {
				claims, err := client.ParseJwtToken(token)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if claims.Name != "admin" {
					t.Fatalf("%s: unexpected user: %s", name, claims.Name)
				}
			}

			if _, err := client.ParseJwtToken(v.Tampered); err == nil {
				t.Fatal("the tampered token is accepted")
			}

			_, err := client.ParseMcpIdentityToken(v.AccessToken, "")
			if err == nil || !strings.Contains(err.Error(), "invalid token type") {
				t.Fatalf("ParseMcpIdentityToken: unexpected error: %v", err)
			}

			if other, ok := others[v.Alg]; ok {
				otherClient := NewClient("http://localhost:8000", "", "", other, "", "")
				if _, err := otherClient.ParseJwtToken(v.AccessToken); err == nil {
					t.Fatal("the token is accepted with another certificate")
				}
				if _, err := otherClient.ParseJwtToken(v.IdToken); err == nil {
					t.Fatal("the token is accepted with another certificate")
				}
			}

			for _, w := range vectors.Vectors {
				if w.Alg == v.Alg {
					continue
				}
				otherClient := NewClient("http://localhost:8000", "", "", w.Certificate, "", "")
				if _, err := otherClient.ParseJwtToken(v.AccessToken); err == nil {
					t.Fatalf("the token is accepted with the %s certificate", w.Alg)
				}
			}
		})
	}
}
