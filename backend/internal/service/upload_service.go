package service

import (
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/storage"
)

// Upload limits, from docs/STORAGE_AND_MEDIA.md.
const (
	maxProductImageBytes = 8 << 20
	maxQuoteImageBytes   = 8 << 20
	maxQuoteModelBytes   = 50 << 20
	uploadURLTTL         = 10 * time.Minute
)

// imageTypes maps an extension to the one content type we sign for it.
var imageTypes = map[string]string{
	"jpg": "image/jpeg", "jpeg": "image/jpeg", "png": "image/png", "webp": "image/webp",
}

// modelTypes are signed as octet-stream. Browsers disagree about what an STL
// is (empty, application/sla, model/stl, application/vnd.ms-pki.stl), so the
// server picks the type and tells the browser which one to send.
var modelTypes = map[string]bool{"stl": true, "3mf": true, "step": true, "stp": true}

// Presigner is what the upload service needs from the storage package. An
// interface so tests can run without the signing code or a network.
type Presigner interface {
	Enabled() bool
	HasPublicURL() bool
	PublicURL(key string) string
	PresignPut(key, contentType string, size int64, private bool, ttl time.Duration) (*storage.PutRequest, error)
	PresignGet(key string, ttl time.Duration) (string, error)
}

type UploadService struct {
	signer Presigner
	now    func() time.Time
}

func NewUploadService(s Presigner) *UploadService {
	return &UploadService{signer: s, now: time.Now}
}

// SignRequest is the browser's description of the file it wants to upload.
type SignRequest struct {
	Filename    string
	ContentType string
	SizeBytes   int64
	// Purpose is optional and admin-only: "social" for Instagram covers.
	Purpose string
}

// SignedUpload is what the browser needs to do the PUT, and what to save.
type SignedUpload struct {
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	Key       string            `json:"key"`
	// PublicURL is set for product images only. Customer files have none.
	PublicURL string `json:"publicUrl,omitempty"`
	ExpiresIn int    `json:"expiresInSeconds"`
}

// SignProductImage is admin-only (the route enforces that).
func (s *UploadService) SignProductImage(r SignRequest) (*SignedUpload, error) {
	if !s.signer.Enabled() {
		return nil, fmt.Errorf("%w: image storage is not set up", ErrUnavailable)
	}
	ext, fields := checkName(r)
	contentType, ok := imageTypes[ext]
	switch {
	case ext != "" && !ok:
		fields["filename"] = "Product images can be .jpg, .png or .webp."
	case ok && r.ContentType != "" && !sameImageType(r.ContentType, contentType):
		fields["contentType"] = "The file type does not match its extension."
	}
	if r.SizeBytes > maxProductImageBytes {
		fields["sizeBytes"] = "Images are capped at 8 MB."
	}
	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}
	if !s.signer.HasPublicURL() {
		return nil, fmt.Errorf("%w: R2_PUBLIC_BASE_URL is not set", ErrUnavailable)
	}
	// Instagram cover images go under their own prefix so the bucket stays
	// tidy. Any other purpose is ignored and treated as a product image:
	// the caller cannot choose a prefix that was not listed here.
	prefix := "product"
	if r.Purpose == "social" {
		prefix = "social"
	}
	return s.sign(prefix, ext, contentType, r.SizeBytes, false)
}

// SignQuoteFile is public. The route rate-limits it.
func (s *UploadService) SignQuoteFile(r SignRequest) (*SignedUpload, error) {
	if !s.signer.Enabled() {
		return nil, fmt.Errorf("%w: file uploads are not set up", ErrUnavailable)
	}
	ext, fields := checkName(r)
	var contentType string
	var limit int64
	switch {
	case modelTypes[ext]:
		contentType, limit = "application/octet-stream", maxQuoteModelBytes
	case imageTypes[ext] != "":
		contentType, limit = imageTypes[ext], maxQuoteImageBytes
		if r.ContentType != "" && !sameImageType(r.ContentType, contentType) {
			fields["contentType"] = "The file type does not match its extension."
		}
	case ext != "":
		fields["filename"] = "We can take .stl, .3mf, .step or .stp models, and .jpg, .png or .webp photos."
	}
	if limit > 0 && r.SizeBytes > limit {
		fields["sizeBytes"] = fmt.Sprintf("That file is over the %d MB limit.", limit>>20)
	}
	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}
	return s.sign("quote", ext, contentType, r.SizeBytes, true)
}

func (s *UploadService) sign(purpose, ext, contentType string, size int64, private bool) (*SignedUpload, error) {
	key, err := storage.NewKey(purpose, ext, s.now())
	if err != nil {
		return nil, fmt.Errorf("make key: %w", err)
	}
	put, err := s.signer.PresignPut(key, contentType, size, private, uploadURLTTL)
	if err != nil {
		return nil, fmt.Errorf("presign: %w", err)
	}
	out := &SignedUpload{
		UploadURL: put.URL, Method: "PUT", Headers: put.Headers, Key: key,
		ExpiresIn: int(uploadURLTTL.Seconds()),
	}
	if !private {
		out.PublicURL = s.signer.PublicURL(key)
	}
	return out, nil
}

// ReadURL turns a stored private key into a 15-minute link. It refuses keys
// that are not ours, so a bad row can never be used to sign a read of an
// arbitrary object.
func (s *UploadService) ReadURL(key string) (string, error) {
	if !storage.IsQuoteModelKey(key) && !storage.IsQuoteImageKey(key) {
		return "", fmt.Errorf("%w: not a customer file key", ErrNotFound)
	}
	return s.signer.PresignGet(key, 15*time.Minute)
}

// Enabled lets callers skip signing quietly when storage is off.
func (s *UploadService) Enabled() bool { return s != nil && s.signer.Enabled() }

func checkName(r SignRequest) (ext string, fields map[string]string) {
	fields = map[string]string{}
	name := strings.TrimSpace(r.Filename)
	switch {
	case name == "":
		fields["filename"] = "Choose a file."
	case len(name) > 200:
		fields["filename"] = "That file name is too long."
	default:
		ext = strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
		if ext == "" {
			fields["filename"] = "That file has no extension."
		}
	}
	if r.SizeBytes <= 0 {
		fields["sizeBytes"] = "That file looks empty."
	}
	return ext, fields
}

func sameImageType(declared, canonical string) bool {
	declared = strings.ToLower(strings.TrimSpace(declared))
	return declared == canonical || (canonical == "image/jpeg" && declared == "image/jpg")
}
