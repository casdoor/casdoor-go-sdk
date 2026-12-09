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
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/asn1"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"

	"github.com/cloudflare/circl/sign"
	"github.com/cloudflare/circl/sign/mldsa/mldsa44"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cloudflare/circl/sign/mldsa/mldsa87"
	"github.com/golang-jwt/jwt/v4"
)

type mlDsaParams struct {
	name          string
	oid           asn1.ObjectIdentifier
	scheme        sign.Scheme
	signatureSize int
}

type compositeParams struct {
	name  string
	oid   asn1.ObjectIdentifier
	mlDsa *mlDsaParams
	// trad is "P-256", "P-384" or "Ed25519"
	trad  string
	ph    crypto.Hash
	label string
}

var (
	mlDsa44 = &mlDsaParams{"ML-DSA-44", asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 3, 17}, mldsa44.Scheme(), mldsa44.SignatureSize}
	mlDsa65 = &mlDsaParams{"ML-DSA-65", asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 3, 18}, mldsa65.Scheme(), mldsa65.SignatureSize}
	mlDsa87 = &mlDsaParams{"ML-DSA-87", asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 3, 19}, mldsa87.Scheme(), mldsa87.SignatureSize}

	mlDsaAlgorithms = []*mlDsaParams{mlDsa44, mlDsa65, mlDsa87}

	compositeAlgorithms = []*compositeParams{
		{"ML-DSA-44-ES256", asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 6, 40}, mlDsa44, "P-256", crypto.SHA256, "COMPSIG-MLDSA44-ECDSA-P256-SHA256"},
		{"ML-DSA-65-ES256", asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 6, 45}, mlDsa65, "P-256", crypto.SHA512, "COMPSIG-MLDSA65-ECDSA-P256-SHA512"},
		{"ML-DSA-65-ES384", asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 6, 46}, mlDsa65, "P-384", crypto.SHA512, "COMPSIG-MLDSA65-ECDSA-P384-SHA512"},
		{"ML-DSA-87-ES384", asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 6, 49}, mlDsa87, "P-384", crypto.SHA512, "COMPSIG-MLDSA87-ECDSA-P384-SHA512"},
		{"ML-DSA-44-Ed25519", asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 6, 39}, mlDsa44, "Ed25519", crypto.SHA512, "COMPSIG-MLDSA44-Ed25519-SHA512"},
	}

	compositePrefix = []byte("CompositeAlgorithmSignatures2025")
)

func init() {
	for _, p := range mlDsaAlgorithms {
		registerPqcSigningMethod(p.name)
	}
	for _, p := range compositeAlgorithms {
		registerPqcSigningMethod(p.name)
	}
}

func registerPqcSigningMethod(alg string) {
	method := &signingMethodPqc{alg: alg}
	jwt.RegisterSigningMethod(alg, func() jwt.SigningMethod {
		return method
	})
}

func getMlDsaParams(alg string) *mlDsaParams {
	for _, p := range mlDsaAlgorithms {
		if p.name == alg {
			return p
		}
	}
	return nil
}

func getCompositeParams(alg string) *compositeParams {
	for _, p := range compositeAlgorithms {
		if p.name == alg {
			return p
		}
	}
	return nil
}

func isPqcAlgorithm(alg string) bool {
	return getMlDsaParams(alg) != nil || getCompositeParams(alg) != nil
}

func getPqcAlgorithmByOid(oid asn1.ObjectIdentifier) string {
	for _, p := range mlDsaAlgorithms {
		if p.oid.Equal(oid) {
			return p.name
		}
	}
	for _, p := range compositeAlgorithms {
		if p.oid.Equal(oid) {
			return p.name
		}
	}
	return ""
}

// pqcPublicKey is an ML-DSA public key, with the traditional public key of a composite algorithm
type pqcPublicKey struct {
	alg   string
	mlDsa sign.PublicKey
	trad  crypto.PublicKey
}

type signingMethodPqc struct {
	alg string
}

func (m *signingMethodPqc) Alg() string {
	return m.alg
}

func (m *signingMethodPqc) Sign(signingString string, key interface{}) (string, error) {
	return "", fmt.Errorf("signing with %s is not supported", m.alg)
}

func (m *signingMethodPqc) Verify(signingString, signature string, key interface{}) error {
	publicKey, ok := key.(*pqcPublicKey)
	if !ok || publicKey.alg != m.alg {
		return jwt.ErrInvalidKeyType
	}
	sig, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return err
	}
	if !pqcVerify(publicKey, []byte(signingString), sig) {
		return jwt.ErrSignatureInvalid
	}
	return nil
}

func hashOf(h crypto.Hash, data []byte) []byte {
	switch h {
	case crypto.SHA384:
		sum := sha512.Sum384(data)
		return sum[:]
	case crypto.SHA512:
		sum := sha512.Sum512(data)
		return sum[:]
	default:
		sum := sha256.Sum256(data)
		return sum[:]
	}
}

// compositeMessage is M' of RFC 10073, with the empty context JOSE requires
func compositeMessage(p *compositeParams, msg []byte) []byte {
	res := append([]byte{}, compositePrefix...)
	res = append(res, p.label...)
	res = append(res, 0)
	return append(res, hashOf(p.ph, msg)...)
}

func pqcVerify(key *pqcPublicKey, msg []byte, signature []byte) bool {
	if p := getMlDsaParams(key.alg); p != nil {
		return len(signature) == p.signatureSize && p.scheme.Verify(key.mlDsa, msg, signature, nil)
	}

	p := getCompositeParams(key.alg)
	if p == nil || len(signature) <= p.mlDsa.signatureSize {
		return false
	}
	message := compositeMessage(p, msg)
	mlDsaSignature, tradSignature := signature[:p.mlDsa.signatureSize], signature[p.mlDsa.signatureSize:]
	if !p.mlDsa.scheme.Verify(key.mlDsa, message, mlDsaSignature, &sign.SignatureOpts{Context: p.label}) {
		return false
	}

	switch tradKey := key.trad.(type) {
	case *ecdsa.PublicKey:
		tradHash := crypto.SHA256
		if p.trad == "P-384" {
			tradHash = crypto.SHA384
		}
		return ecdsa.VerifyASN1(tradKey, hashOf(tradHash, message), tradSignature)
	case ed25519.PublicKey:
		return len(tradSignature) == ed25519.SignatureSize && ed25519.Verify(tradKey, message, tradSignature)
	}
	return false
}

func parseUncompressedEcPublicKey(curve elliptic.Curve, data []byte) (*ecdsa.PublicKey, error) {
	var err error
	switch curve {
	case elliptic.P256():
		_, err = ecdh.P256().NewPublicKey(data)
	case elliptic.P384():
		_, err = ecdh.P384().NewPublicKey(data)
	default:
		err = errors.New("unsupported curve")
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || data[0] != 4 {
		return nil, errors.New("the ECDSA public key is not an uncompressed point")
	}
	size := (len(data) - 1) / 2
	return &ecdsa.PublicKey{
		Curve: curve,
		X:     new(big.Int).SetBytes(data[1 : 1+size]),
		Y:     new(big.Int).SetBytes(data[1+size:]),
	}, nil
}

func unmarshalPqcPublicKey(alg string, data []byte) (*pqcPublicKey, error) {
	params := getMlDsaParams(alg)
	composite := getCompositeParams(alg)
	if composite != nil {
		params = composite.mlDsa
	}
	if params == nil {
		return nil, fmt.Errorf("unsupported post-quantum algorithm: %s", alg)
	}

	size := params.scheme.PublicKeySize()
	if len(data) < size || (composite == nil && len(data) != size) {
		return nil, fmt.Errorf("the %s public key has a wrong length", alg)
	}
	mlDsaKey, err := params.scheme.UnmarshalBinaryPublicKey(data[:size])
	if err != nil {
		return nil, err
	}
	res := &pqcPublicKey{alg: alg, mlDsa: mlDsaKey}
	if composite == nil {
		return res, nil
	}

	tradData := data[size:]
	switch composite.trad {
	case "P-256":
		res.trad, err = parseUncompressedEcPublicKey(elliptic.P256(), tradData)
	case "P-384":
		res.trad, err = parseUncompressedEcPublicKey(elliptic.P384(), tradData)
	case "Ed25519":
		if len(tradData) != ed25519.PublicKeySize {
			return nil, errors.New("the Ed25519 public key has a wrong length")
		}
		res.trad = ed25519.PublicKey(tradData)
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

type pqcAlgorithmIdentifier struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

type pqcSubjectPublicKeyInfo struct {
	Algorithm pqcAlgorithmIdentifier
	PublicKey asn1.BitString
}

type pqcCertificate struct {
	TbsCertificate     asn1.RawValue
	SignatureAlgorithm asn1.RawValue
	Signature          asn1.BitString
}

type pqcTbsCertificate struct {
	Version            int `asn1:"optional,explicit,default:0,tag:0"`
	SerialNumber       asn1.RawValue
	SignatureAlgorithm asn1.RawValue
	Issuer             asn1.RawValue
	Validity           asn1.RawValue
	Subject            asn1.RawValue
	PublicKey          asn1.RawValue
}

// parsePqcPublicKey reads the ML-DSA or composite public key of a certificate or a PUBLIC KEY in PEM, which must
// belong to alg
func parsePqcPublicKey(certificatePem string, alg string) (*pqcPublicKey, error) {
	block, _ := pem.Decode([]byte(certificatePem))
	if block == nil {
		return nil, errors.New("the certificate is not in PEM")
	}

	spkiDer := block.Bytes
	if block.Type == "CERTIFICATE" {
		var certificate pqcCertificate
		if _, err := asn1.Unmarshal(block.Bytes, &certificate); err != nil {
			return nil, err
		}
		var tbs pqcTbsCertificate
		if _, err := asn1.Unmarshal(certificate.TbsCertificate.FullBytes, &tbs); err != nil {
			return nil, err
		}
		spkiDer = tbs.PublicKey.FullBytes
	}

	var info pqcSubjectPublicKeyInfo
	if rest, err := asn1.Unmarshal(spkiDer, &info); err != nil {
		return nil, err
	} else if len(rest) != 0 {
		return nil, errors.New("trailing data after the public key")
	}
	certAlg := getPqcAlgorithmByOid(info.Algorithm.Algorithm)
	if certAlg == "" {
		return nil, fmt.Errorf("the certificate is not an ML-DSA or composite ML-DSA certificate, the token uses: %s", alg)
	}
	if certAlg != alg {
		return nil, fmt.Errorf("the certificate is for %s, the token uses: %s", certAlg, alg)
	}
	return unmarshalPqcPublicKey(alg, info.PublicKey.RightAlign())
}
