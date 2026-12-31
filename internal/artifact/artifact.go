// Package artifact implements deterministic ZIP packaging, Ed25519 signatures and a local registry.
package artifact

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"niceshoply-plugin-kit/internal/manifest"
)

type FileEntry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Metadata struct {
	ID       string      `json:"id"`
	Version  string      `json:"version"`
	Runtime  string      `json:"runtime"`
	Artifact string      `json:"artifact"`
	Checksum string      `json:"checksum"`
	Files    []FileEntry `json:"files"`
}

type PackageResult struct {
	ArtifactPath string
	ManifestPath string
	Metadata     Metadata
}

func Package(dir, outDir string) (PackageResult, error) {
	var result PackageResult
	validator := manifest.NewValidator()
	report := validator.ValidateDir(dir)
	if !report.Valid {
		return result, fmt.Errorf("manifest validation failed: %+v", report.Errors)
	}
	m, _, err := manifest.ReadFile(dir)
	if err != nil {
		return result, err
	}
	if outDir == "" {
		outDir = filepath.Join(dir, "dist")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return result, err
	}
	absDir, _ := filepath.Abs(dir)
	absOut, _ := filepath.Abs(outDir)
	var files []string
	err = filepath.WalkDir(absDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != absDir && (entry.Name() == ".git" || entry.Name() == "node_modules" || entry.Name() == "dist" || entry.Name() == "build" || path == absOut) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			return fmt.Errorf("only regular files can be packaged: %s", path)
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return result, err
	}
	sort.Strings(files)
	base := m.ID + "-" + m.Version
	artifactPath := filepath.Join(outDir, base+".zip")
	zipFile, err := os.Create(artifactPath)
	if err != nil {
		return result, err
	}
	writer := zip.NewWriter(zipFile)
	metadata := Metadata{ID: m.ID, Version: m.Version, Runtime: m.Runtime.Type, Artifact: base + ".zip", Files: []FileEntry{}}
	for _, path := range files {
		relative, err := filepath.Rel(absDir, path)
		if err != nil {
			return result, closeWithError(zipFile, writer, err)
		}
		relative = filepath.ToSlash(relative)
		data, err := os.ReadFile(path)
		if err != nil {
			return result, closeWithError(zipFile, writer, err)
		}
		header := &zip.FileHeader{Name: relative, Method: zip.Deflate}
		header.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		entryWriter, err := writer.CreateHeader(header)
		if err == nil {
			_, err = entryWriter.Write(data)
		}
		if err != nil {
			return result, closeWithError(zipFile, writer, err)
		}
		info, _ := os.Stat(path)
		metadata.Files = append(metadata.Files, FileEntry{Path: relative, Size: info.Size(), SHA256: checksum(data)})
	}
	if err := writer.Close(); err != nil {
		_ = zipFile.Close()
		return result, err
	}
	if err := zipFile.Close(); err != nil {
		return result, err
	}
	artifactData, err := os.ReadFile(artifactPath)
	if err != nil {
		return result, err
	}
	metadata.Checksum = checksum(artifactData)
	manifestPath := filepath.Join(outDir, base+".manifest.json")
	if err := writeJSON(manifestPath, metadata); err != nil {
		return result, err
	}
	return PackageResult{ArtifactPath: artifactPath, ManifestPath: manifestPath, Metadata: metadata}, nil
}

func closeWithError(file *os.File, writer *zip.Writer, cause error) error {
	_ = writer.Close()
	_ = file.Close()
	return cause
}

func checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func Keygen(prefix string) (privatePath, publicPath string, err error) {
	if prefix == "" {
		return "", "", errors.New("key output prefix is required")
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return "", "", err
	}
	publicDER, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		return "", "", err
	}
	privatePath, publicPath = prefix+".key", prefix+".pub"
	if err := os.MkdirAll(filepath.Dir(prefix), 0o755); err != nil && filepath.Dir(prefix) != "." {
		return "", "", err
	}
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})
	if err := writeNew(privatePath, privatePEM, 0o600); err != nil {
		return "", "", err
	}
	if err := writeNew(publicPath, publicPEM, 0o644); err != nil {
		return "", "", err
	}
	return privatePath, publicPath, nil
}

func writeNew(path string, data []byte, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

type Signature struct {
	Algorithm string `json:"algorithm"`
	Artifact  string `json:"artifact"`
	Checksum  string `json:"checksum"`
	Signature string `json:"signature"`
}

func Sign(artifactPath, keyPath string) (string, error) {
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return "", fmt.Errorf("read private key: %w", err)
	}
	block, _ := pem.Decode(keyPEM)
	if block == nil {
		return "", errors.New("private key must be PKCS#8 PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return "", err
	}
	private, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return "", errors.New("key is not Ed25519")
	}
	data, err := os.ReadFile(artifactPath)
	if err != nil {
		return "", err
	}
	signature := Signature{Algorithm: "Ed25519", Artifact: filepath.Base(artifactPath), Checksum: checksum(data), Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(private, data))}
	path := artifactPath + ".sig"
	return path, writeJSON(path, signature)
}

func Verify(artifactPath, publicPath string) error {
	data, err := os.ReadFile(artifactPath)
	if err != nil {
		return err
	}
	signatureData, err := os.ReadFile(artifactPath + ".sig")
	if err != nil {
		return fmt.Errorf("read signature: %w", err)
	}
	var signature Signature
	if err := json.Unmarshal(signatureData, &signature); err != nil {
		return err
	}
	actualChecksum := checksum(data)
	if signature.Algorithm != "Ed25519" || signature.Checksum != actualChecksum {
		return errors.New("artifact checksum mismatch")
	}
	metadataPath := strings.TrimSuffix(artifactPath, filepath.Ext(artifactPath)) + ".manifest.json"
	if metadataData, readErr := os.ReadFile(metadataPath); readErr == nil {
		var metadata Metadata
		if json.Unmarshal(metadataData, &metadata) != nil || metadata.Checksum != actualChecksum {
			return errors.New("package manifest checksum mismatch")
		}
	}
	publicPEM, err := os.ReadFile(publicPath)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(publicPEM)
	if block == nil {
		return errors.New("public key must be PKIX PEM")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return err
	}
	public, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return errors.New("key is not Ed25519")
	}
	sig, err := base64.StdEncoding.DecodeString(signature.Signature)
	if err != nil || !ed25519.Verify(public, data, sig) {
		return errors.New("Ed25519 signature verification failed")
	}
	return nil
}

func Publish(artifactPath, registry string) error {
	metadataPath := strings.TrimSuffix(artifactPath, filepath.Ext(artifactPath)) + ".manifest.json"
	metadataData, err := os.ReadFile(metadataPath)
	if err != nil {
		return fmt.Errorf("package manifest is required: %w", err)
	}
	var metadata Metadata
	if err := json.Unmarshal(metadataData, &metadata); err != nil {
		return err
	}
	data, err := os.ReadFile(artifactPath)
	if err != nil {
		return err
	}
	if checksum(data) != metadata.Checksum {
		return errors.New("artifact checksum mismatch")
	}
	if err := os.MkdirAll(registry, 0o755); err != nil {
		return err
	}
	for _, source := range []string{artifactPath, metadataPath, artifactPath + ".sig"} {
		if _, err := os.Stat(source); os.IsNotExist(err) && strings.HasSuffix(source, ".sig") {
			continue
		}
		if err := copyFile(source, filepath.Join(registry, filepath.Base(source))); err != nil {
			return err
		}
	}
	indexPath := filepath.Join(registry, "index.json")
	index := RegistryIndex{Plugins: []Release{}}
	if indexData, err := os.ReadFile(indexPath); err == nil {
		if err := json.Unmarshal(indexData, &index); err != nil {
			return fmt.Errorf("invalid registry index: %w", err)
		}
	}
	release := Release{ID: metadata.ID, Version: metadata.Version, Runtime: metadata.Runtime, Artifact: filepath.Base(artifactPath), Checksum: metadata.Checksum}
	replaced := false
	for i := range index.Plugins {
		if index.Plugins[i].ID == metadata.ID && index.Plugins[i].Version == metadata.Version {
			index.Plugins[i] = release
			replaced = true
		}
	}
	if !replaced {
		index.Plugins = append(index.Plugins, release)
	}
	sort.Slice(index.Plugins, func(i, j int) bool {
		if index.Plugins[i].ID == index.Plugins[j].ID {
			return index.Plugins[i].Version < index.Plugins[j].Version
		}
		return index.Plugins[i].ID < index.Plugins[j].ID
	})
	return writeJSON(indexPath, index)
}

type Release struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Runtime  string `json:"runtime"`
	Artifact string `json:"artifact"`
	Checksum string `json:"checksum"`
}

type RegistryIndex struct {
	Plugins []Release `json:"plugins"`
}

func copyFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.Create(destination)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		return err
	}
	return output.Close()
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
