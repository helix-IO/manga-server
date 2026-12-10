package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"manga-server/zipreader"
	"mime"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
)

type server struct {
	entries     []zipreader.Entry
	archivePath string
}

var errIndexOutOfBounds = errors.New("index out of bounds")

func openArchive(path string) ([]zipreader.Entry, error) {
	entries, err := zipreader.OpenAndReadMetadata(path)
	if err != nil {
		return nil, fmt.Errorf("open archive: %s: %w", path, err)
	}
	return entries, nil
}

func isImage(name string) bool {
	switch name {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif":
		return true
	default:
		return false
	}
}

func getPage(index string, entries []zipreader.Entry) (zipreader.Entry, error) {
	indexInt, err := strconv.Atoi(index)
	if err != nil {
		return zipreader.Entry{}, err
	}
	if indexInt >= len(entries) || indexInt < 0 {
		return zipreader.Entry{}, fmt.Errorf("page: %d: %w", indexInt, errIndexOutOfBounds)
	}
	return entries[indexInt], nil
}

func (s *server) servePage(w http.ResponseWriter, r *http.Request) {
	index := r.PathValue("index")
	entries := s.entries
	page, err := getPage(index, entries)
	if err != nil {
		if errors.Is(err, errIndexOutOfBounds) {
			http.Error(w, "page not found", http.StatusNotFound)
			slog.Debug("page index out of bounds", "index", index)
			return
		}
		if errors.As(err, new(*strconv.NumError)) {
			http.Error(w, "bad page index", http.StatusBadRequest)
			slog.Debug("page index cannot be converted to number", "index", index)
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	rc, err := zipreader.OpenEntry(s.archivePath, page)
	if err != nil {
		http.Error(w, "can't open page", http.StatusInternalServerError)
		slog.Error("can't open page in archive", "page", page.Name, "archive", s.archivePath, "err", err)
		return
	}
	defer rc.Close()
	contentType := mime.TypeByExtension(strings.ToLower(path.Ext(page.Name)))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.FormatUint(page.UncompressedSize, 10))
	n, err := io.Copy(w, rc)
	if err != nil {
		slog.Error("error while writing data into response", "error", err)
		return
	}
	slog.Debug("served page", "page", page.Name, "bytes", n)
}

func naturalCompare(a string, b string) int {
	a = strings.ToLower(a)
	b = strings.ToLower(b)
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if '0' <= a[i] && a[i] <= '9' && '0' <= b[j] && b[j] <= '9' {
			numi, numj := 0, 0
			for i < len(a) && '0' <= a[i] && a[i] <= '9' {
				numi = numi*10 + (int(a[i]) - '0')
				i++
			}
			for j < len(b) && '0' <= b[j] && b[j] <= '9' {
				numj = numj*10 + (int(b[j]) - '0')
				j++
			}
			if numi < numj {
				return -1
			}
			if numi > numj {
				return 1
			}
			continue
		}
		if a[i] < b[j] {
			return -1
		}
		if a[i] > b[j] {
			return 1
		}
		i++
		j++
	}
	if i == len(a) && j < len(b) {
		return -1
	}
	if j == len(b) && i < len(a) {
		return 1
	}
	return strings.Compare(a, b)
}

func filterEntries(entries []zipreader.Entry) []zipreader.Entry {
	filteredEntries := make([]zipreader.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		if strings.HasPrefix(entry.Name, "__MACOSX/") {
			continue
		}
		if strings.HasPrefix(path.Base(entry.Name), "._") {
			continue
		}
		if isImage(strings.ToLower(path.Ext(entry.Name))) {
			filteredEntries = append(filteredEntries, entry)
		}
	}
	slices.SortFunc(filteredEntries, func(a, b zipreader.Entry) int {
		return naturalCompare(a.Name, b.Name)
	})
	return filteredEntries
}

func run() error {
	archivePath := flag.String("archive", "", "path to archive to serve")
	addr := flag.String("addr", ":8080", "on what address listen and serve")
	flag.Parse()
	if *archivePath == "" {
		return fmt.Errorf("missing required -archive flag")
	}
	entries, err := openArchive(*archivePath)
	if err != nil {
		return fmt.Errorf("cannot open archive %s: %w", *archivePath, err)
	}
	entries = filterEntries(entries)
	s := &server{entries: entries, archivePath: *archivePath}
	var _ http.HandlerFunc = s.servePage // signature of servePage verification
	router := http.NewServeMux()
	router.HandleFunc("GET /pages/{index}", s.servePage)
	err = http.ListenAndServe(*addr, router)
	if err != nil {
		return fmt.Errorf("http listen and serve error: %w", err)
	}
	return nil
}

func main() {
	err := run()
	if err != nil {
		slog.Error("server failed", "err", err)
		os.Exit(1)
	}
}
