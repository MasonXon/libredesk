package media

import (
	"bytes"
	"io"
	"testing"

	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/zerodha/logf"
)

type memoryMediaStore struct {
	files map[string][]byte
}

func (s *memoryMediaStore) Put(name, _ string, content io.ReadSeeker) (string, error) {
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	data, err := io.ReadAll(content)
	if err != nil {
		return "", err
	}
	s.files[name] = data
	return name, nil
}

func (s *memoryMediaStore) Delete(name string) error {
	delete(s.files, name)
	return nil
}

func (s *memoryMediaStore) GetURL(name, _, _ string) string {
	return "https://support.example.com/uploads/" + name
}

func (s *memoryMediaStore) GetBlob(name string) ([]byte, error) {
	data := s.files[name]
	if data == nil {
		return nil, io.EOF
	}
	return bytes.Clone(data), nil
}

func (s *memoryMediaStore) Name() string                                         { return "fs" }
func (s *memoryMediaStore) SignedURLValidator() func(string, string, int64) bool { return nil }

func TestUploadInlineImageRecordsUploader(t *testing.T) {
	db := testutil.NewDB(t, "inline_image_owner")
	lo := logf.New(logf.Opts{Writer: io.Discard})
	store := &memoryMediaStore{files: map[string][]byte{}}
	manager := &Manager{
		store:   store,
		lo:      &lo,
		i18n:    testutil.NewI18n(t),
		rootURL: func() string { return "https://support.example.com" },
	}
	if err := dbutil.ScanSQLFile("queries.sql", &manager.queries, db, efs); err != nil {
		t.Fatal(err)
	}
	var userID int
	if err := db.Get(&userID, `INSERT INTO users (type, first_name, last_name) VALUES ('agent', 'Agent', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}

	media, err := manager.UploadInlineImage(" shot.png ", "image/png", []byte("image"), userID)
	if err != nil {
		t.Fatalf("UploadInlineImage: %v", err)
	}
	if !media.UploadedBy.Valid || media.UploadedBy.Int != userID {
		t.Fatalf("UploadedBy = %v, want %d", media.UploadedBy, userID)
	}
	if !media.Private || media.Disposition.String != "inline" || media.Filename != "shot.png" {
		t.Fatalf("media = %+v", media)
	}
	if !media.Model.Valid || media.Model.String != "messages" {
		t.Fatalf("Model = %v, want messages", media.Model)
	}
}

func TestUploadInlineImageRejectsUnsafeTypes(t *testing.T) {
	manager := &Manager{}
	for _, contentType := range []string{"image/svg+xml", "text/html", "application/pdf"} {
		if _, err := manager.UploadInlineImage("file", contentType, []byte("data"), 1); err == nil {
			t.Errorf("UploadInlineImage accepted %q", contentType)
		}
	}
}
