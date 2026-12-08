package zipreader

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

const nameDir string = "dirfile/"
const nameCompressed string = "compressed.txt"
const nameUncompressed string = "uncompressed.txt"

const dataCompressed string = "hello, compressed"
const dataUncompressed string = "hello, uncompressed"

func TestOpenAndReadMetadata(t *testing.T) {
	zippath := createTestZip(t)
	entries, err := OpenAndReadMetadata(zippath)
	if err != nil {
		t.Fatalf("Error OpenAndReadMetadata in TestOpenAndReadMetadata: %v", err)
	}

	want := []struct {
		name             string
		isDir            bool
		method           uint16
		uncompressedSize uint64
	}{
		{name: nameDir, isDir: true, method: zip.Store, uncompressedSize: 0},
		{name: nameUncompressed, isDir: false, method: zip.Store, uncompressedSize: uint64(len(dataUncompressed))},
		{name: nameCompressed, isDir: false, method: zip.Deflate, uncompressedSize: uint64(len(dataCompressed))},
	}

	if len(entries) != len(want) {
		t.Fatalf("expected %d entries, got %d", len(want), len(entries))
	}

	for i, w := range want {
		got := entries[i]
		if got.Name != w.name {
			t.Errorf("entry[%d].Name = %q, want %q", i, got.Name, w.name)
		}
		if got.IsDir != w.isDir {
			t.Errorf("entry[%d].IsDir = %v, want %v", i, got.IsDir, w.isDir)
		}
		if got.Method != w.method {
			t.Errorf("entry[%d].Method = %d, want %d", i, got.Method, w.method)
		}
		if got.UncompressedSize != w.uncompressedSize {
			t.Errorf("entry[%d].UncompressedSize = %d, want %d", i, got.UncompressedSize, w.uncompressedSize)
		}
		if got.Offset <= 0 {
			t.Errorf("entry[%d].Offset = %d, want > 0", i, got.Offset)
		}
		if !w.isDir && got.CompressedSize == 0 {
			t.Errorf("entry[%d].CompressedSize = 0, want > 0", i)
		}
		if w.method == zip.Store && got.CompressedSize != got.UncompressedSize {
			t.Errorf("entry[%d] stored CompressedSize = %d, want %d", i, got.CompressedSize, got.UncompressedSize)
		}
	}
}

func checkEntry(t *testing.T, zippath string, entry Entry, expectedData string, expectedFolder bool) {
	t.Helper()
	data, err := OpenEntry(zippath, entry)
	if errors.Is(err, errReadFolder) {
		if expectedFolder {
			return
		}
		t.Fatalf("OpenEntry type and expected type doesn't match; Error: %v", err)
	}
	if err != nil {
		t.Fatalf("Error OpenEntry %s in TestOpenEntry: %v", entry.Name, err)
	}
	if expectedFolder && err == nil {
		t.Fatalf("OpenEntry type and expected type doesn't match; Error: %v", err)
	}
	output, err := io.ReadAll(data)
	if err != nil {
		t.Fatalf("Error reading data from %s in TestOpenEntry: %v", entry.Name, err)
	}
	if string(output) != expectedData {
		t.Fatalf("Expected data and extracted data doesn't match; Expected: %s; Got: %s", expectedData, string(output))
	}
	t.Logf("Read %d bytes from %s: %q", len(output), entry.Name, string(output))
	err = data.Close()
	if err != nil {
		t.Fatalf("Error closing EntryData from %s in TestOpenEntry: %v", entry.Name, err)
	}
}

func TestOpenEntry(t *testing.T) {
	zippath := createTestZip(t)
	entries, err := OpenAndReadMetadata(zippath)
	if err != nil {
		t.Fatalf("Error OpenAndReadMetadata in TestOpenEntry: %v", err)
	}

	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}

	checkEntry(t, zippath, entries[0], "", true)
	checkEntry(t, zippath, entries[1], dataUncompressed, false)
	checkEntry(t, zippath, entries[2], dataCompressed, false)
}

func createTestZip(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("Error while creating test archive: %v", err)
	}
	w := zip.NewWriter(file)
	if _, err := w.CreateHeader(&zip.FileHeader{Name: nameDir}); err != nil {
		t.Fatalf("Error while creating dir entry: %v", err)
	}

	wr, err := w.CreateHeader(&zip.FileHeader{Name: nameUncompressed, Method: zip.Store})
	if err != nil {
		t.Fatalf("Error while creating uncompressed file: %v", err)
	}
	_, err = wr.Write([]byte(dataUncompressed))
	if err != nil {
		t.Fatalf("Error while writing to uncompressed file: %v", err)
	}

	wr, err = w.CreateHeader(&zip.FileHeader{Name: nameCompressed, Method: zip.Deflate})
	if err != nil {
		t.Fatalf("Error while creating compressed file: %v", err)
	}
	_, err = wr.Write([]byte(dataCompressed))
	if err != nil {
		t.Fatalf("Error while writing to compressed file: %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Error while closing zip writer: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Error while closing test archive: %v", err)
	}
	return path
}
