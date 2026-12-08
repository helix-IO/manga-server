package zipreader

import (
	"archive/zip"
	"compress/flate"
	"errors"
	"fmt"
	"io"
	"os"
)

type Entry struct {
	Name             string
	IsDir            bool
	Offset           int64
	CompressedSize   uint64
	UncompressedSize uint64
	Method           uint16
}

var errReadFolder = errors.New("cannot read a folder")

type EntryData struct {
	archive          *os.File
	section          *io.SectionReader
	dataUncompressed io.ReadCloser
	flated           bool
}

func (e EntryData) Read(p []byte) (int, error) {
	if e.flated {
		n, err := e.dataUncompressed.Read(p)
		if err == io.EOF {
			return n, err
		}
		if err != nil {
			return n, fmt.Errorf("reading deflated file: %w", err)
		}
		return n, nil
	}
	n, err := e.section.Read(p)
	if err == io.EOF {
		return n, err
	}
	if err != nil {
		return n, fmt.Errorf("reading stored file: %w", err)
	}
	return n, nil
}

func (e EntryData) Close() error {
	var err error
	if e.flated {
		err1 := e.dataUncompressed.Close()
		if err1 != nil {
			err1 = fmt.Errorf("closing uncompressed file: %w", err1)
		}
		err = errors.Join(err, err1)
	}
	err1 := e.archive.Close()
	if err1 != nil {
		err1 = fmt.Errorf("closing archive: %w", err1)
	}
	err = errors.Join(err, err1)
	return err
}

func OpenEntry(archivePath string, entry Entry) (io.ReadCloser, error) {
	if entry.IsDir {
		return nil, fmt.Errorf("opening archive %s with file %s: %w", archivePath, entry.Name, errReadFolder)
	}
	archive, err := os.Open(archivePath)
	if err != nil {
		return nil, fmt.Errorf("opening archive %s: %w", archivePath, err)
	}
	filedata := io.NewSectionReader(archive, entry.Offset, int64(entry.CompressedSize))
	data := EntryData{archive: archive, section: filedata, flated: false, dataUncompressed: nil}
	switch entry.Method {
	case zip.Store:
		break
	case zip.Deflate:
		data.flated = true
		data.dataUncompressed = flate.NewReader(filedata)
	default:
		archive.Close()
		return nil, fmt.Errorf("unsupported compression method %d: file: %s, archive: %s", entry.Method, entry.Name, archivePath)
	}
	return data, nil
}

func OpenAndReadMetadata(path string) ([]Entry, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("opening archive %s: %w", path, err)
	}
	defer r.Close()
	entries := make([]Entry, 0, len(r.File))
	for _, f := range r.File {
		var newEntry Entry
		newEntry.Name = f.Name
		newEntry.IsDir = f.FileInfo().IsDir()
		newEntry.Method = f.Method
		newEntry.Offset, err = f.DataOffset()
		if err != nil {
			return nil, fmt.Errorf("reading data offset for %s: %w", f.Name, err)
		}
		newEntry.CompressedSize = f.CompressedSize64
		newEntry.UncompressedSize = f.UncompressedSize64
		entries = append(entries, newEntry)
	}
	return entries, nil
}
