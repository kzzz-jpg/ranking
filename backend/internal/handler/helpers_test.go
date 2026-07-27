package handler

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestSlugify(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Hello World", "hello-world"},
		{"  ICPC 2024 Regional ", "icpc-2024-regional"},
		{"Café—Münster #2!", "cafémünster-2"}, // em-dash is dropped (not a separator), no dash inserted
		{"___---___", ""},
		{"already-clean", "already-clean"},
		{"台灣大學程式設計競賽", "台灣大學程式設計競賽"},
		{"A_B C", "a-b-c"},
		{"a  b", "a-b"}, // exactly two separators collapse to one
	}
	for _, c := range cases {
		got := slugify(c.in)
		if got != c.want {
			t.Errorf("slugify(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSlugify_NoLeadingOrTrailingDashes(t *testing.T) {
	for _, in := range []string{"-hello-", "--x--", " a  b ", "a--b", "  -x-  "} {
		got := slugify(in)
		if len(got) > 0 && (got[0] == '-' || got[len(got)-1] == '-') {
			t.Errorf("slugify(%q) = %q has edge dash", in, got)
		}
	}
}

// TestSlugify_CollapsesMultipleSeparators verifies that three or more
// consecutive separators collapse to a single dash (previously a bug: a single
// ReplaceAll pass left an internal double dash like "a--b").
func TestSlugify_CollapsesMultipleSeparators(t *testing.T) {
	cases := []struct{ in, want string }{
		{"a   b", "a-b"},      // three spaces
		{"a----b", "a-b"},     // four dashes
		{"a__b", "a-b"},       // underscores
		{"  a   b   c  ", "a-b-c"},
		{"a - - b", "a-b"},    // separators around dropped chars
	}
	for _, c := range cases {
		got := slugify(c.in)
		if got != c.want {
			t.Errorf("slugify(%q) = %q, want %q", c.in, got, c.want)
		}
		// No internal double dash may remain.
		if strings.Contains(got, "--") {
			t.Errorf("slugify(%q) = %q still contains double dash", c.in, got)
		}
	}
}

func TestAtoiSafe(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"0", 0},
		{"42", 42},
		{"12345", 12345},
		{"12a3", 0},
		{"-5", 0},
		{" 7", 0},
		{"abc", 0},
	}
	for _, c := range cases {
		if got := atoiSafe(c.in); got != c.want {
			t.Errorf("atoiSafe(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestNullableTime(t *testing.T) {
	if got := nullableTime(time.Time{}); got != "" {
		t.Errorf("nullableTime(zero) = %q, want empty", got)
	}
	want := "2024-03-01T12:00:00Z"
	tm := time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)
	if got := nullableTime(tm); got != want {
		t.Errorf("nullableTime = %q, want %q", got, want)
	}
	// Non-UTC input should be formatted in UTC.
	loc, _ := time.LoadLocation("Asia/Taipei")
	taipei := time.Date(2024, 3, 1, 20, 0, 0, 0, loc)
	if got := nullableTime(taipei); got != "2024-03-01T12:00:00Z" {
		t.Errorf("nullableTime non-UTC = %q, want 2024-03-01T12:00:00Z", got)
	}
}

func TestPathInt64(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Params = gin.Params{{Key: "id", Value: "123"}}
	if got := pathInt64(c, "id"); got != 123 {
		t.Errorf("pathInt64 = %d, want 123", got)
	}
	c.Params = gin.Params{{Key: "id", Value: "abc"}}
	if got := pathInt64(c, "id"); got != 0 {
		t.Errorf("pathInt64(abc) = %d, want 0", got)
	}
	if got := pathInt64(c, "missing"); got != 0 {
		t.Errorf("pathInt64(missing) = %d, want 0", got)
	}
}

// multipartWriter writes a multipart/form-data body with a "file" field
// containing fileBytes and the given string fields. It returns the writer so
// the caller can set Content-Type from FormDataContentType().
func multipartWriter(t *testing.T, buf *bytes.Buffer, fileBytes []byte, fields map[string]string) *multipart.Writer {
	t.Helper()
	mw := multipart.NewWriter(buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := mw.CreateFormFile("file", "upload.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(fileBytes); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return mw
}
