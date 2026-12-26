// Package fakemeta is a made-up Meta: the few Graph API calls modules/social makes, answered from memory. Tests use it,
// and so does the local demo, where a person can try the Facebook and Instagram chats without any real page. Nothing here
// talks to the network.
package fakemeta

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
)

// Page is a made-up Facebook page with its Instagram account, known by its key.
type Page struct{ Token, ID, Name, InstagramID, InstagramName string }

// Pages: the two the demo has.
var Pages = []Page{
	{"demo-seoul", "9000000001", "Eduline Seoul", "9100000001", "eduline_seoul"},
	{"demo-llc", "9000000002", "Eduline LLC", "9100000002", "eduline_llc"},
}

// Sent is a message the module sent.
type Sent struct {
	Page, To, Text, Tag, FileType string
	File                          []byte
	MID                           string
}

type Server struct {
	mu         sync.Mutex
	names      map[string]map[string]string
	files      map[string][]byte
	sent       []Sent
	subscribed map[string]string
	fail       func(r *http.Request) (status int, body string)
	next       int
}

func New() *Server {
	return &Server{names: map[string]map[string]string{}, files: map[string][]byte{}, subscribed: map[string]string{}}
}

// Person gives a made-up person a name.
func (s *Server) Person(id, first, last, username string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names[id] = map[string]string{"id": id, "first_name": first, "last_name": last, "name": strings.TrimSpace(first + " " + last), "username": username}
}

// PutFile keeps a file a person "sent" and answers its address.
func (s *Server) PutFile(name string, content []byte) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[name] = content
	return "https://files.fake.invalid/files/" + name
}

// Fail makes calls go wrong: status 0 = answer as usual. A body that isn't a Graph error is Meta being down.
func (s *Server) Fail(f func(r *http.Request) (status int, body string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = f
}

func (s *Server) Sent() []Sent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Sent{}, s.sent...)
}

// Subscribed: the fields a page's events were asked for.
func (s *Server) Subscribed(page string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.subscribed[page]
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func graphError(w http.ResponseWriter, code int, msg string) {
	reply(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"message": msg, "code": code}})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	fail := s.fail
	s.mu.Unlock()
	if fail != nil {
		if status, body := fail(r); status != 0 {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := strings.Trim(r.URL.Path, "/")
	if name, ok := strings.CutPrefix(path, "files/"); ok {
		if b, ok := s.files[name]; ok {
			_, _ = w.Write(b)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if v, rest, ok := strings.Cut(path, "/"); ok && strings.HasPrefix(v, "v") && strings.Contains(v, ".") {
		path = rest
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if path == "debug_token" {
		reply(w, 200, map[string]any{"data": map[string]any{"is_valid": true, "expires_at": 0}})
		return
	}
	var page *Page
	for i := range Pages {
		if Pages[i].Token == token {
			page = &Pages[i]
		}
	}
	if page == nil {
		graphError(w, 190, "Invalid OAuth access token.")
		return
	}
	switch {
	case path == "me":
		reply(w, 200, map[string]any{"id": page.ID, "name": page.Name,
			"instagram_business_account": map[string]string{"id": page.InstagramID, "username": page.InstagramName}})
	case path == page.ID+"/subscribed_apps":
		s.subscribed[page.ID] = ""
		if r.Method == http.MethodPost {
			s.subscribed[page.ID] = r.FormValue("subscribed_fields")
		}
		reply(w, 200, map[string]any{"success": true})
	case path == page.ID+"/messages" && r.Method == http.MethodPost:
		s.message(w, r, page)
	case r.Method == http.MethodGet && s.names[path] != nil:
		reply(w, 200, s.names[path])
	default:
		graphError(w, 100, "Unsupported request")
	}
}

func (s *Server) message(w http.ResponseWriter, r *http.Request, page *Page) {
	var in struct {
		Recipient struct {
			ID string `json:"id"`
		} `json:"recipient"`
		Message struct {
			Text       string `json:"text"`
			Attachment *struct {
				Type string `json:"type"`
			} `json:"attachment"`
		} `json:"message"`
		Tag string `json:"tag"`
	}
	x := Sent{Page: page.ID}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		_ = json.Unmarshal([]byte(r.FormValue("recipient")), &in.Recipient)
		_ = json.Unmarshal([]byte(r.FormValue("message")), &in.Message)
		in.Tag = r.FormValue("tag")
		if f, _, err := r.FormFile("filedata"); err == nil {
			x.File, _ = io.ReadAll(f)
			_ = f.Close()
		}
	} else if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		graphError(w, 100, "bad JSON")
		return
	}
	if in.Recipient.ID == "" || (in.Message.Text == "" && x.File == nil) {
		graphError(w, 100, "Invalid parameter")
		return
	}
	s.next++
	x.To, x.Text, x.Tag, x.MID = in.Recipient.ID, in.Message.Text, in.Tag, "fake-mid-"+page.ID+"-"+itoa(s.next)
	if in.Message.Attachment != nil {
		x.FileType = in.Message.Attachment.Type
	}
	s.sent = append(s.sent, x)
	reply(w, 200, map[string]any{"recipient_id": x.To, "message_id": x.MID})
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// Client calls the made-up Meta in this process, whatever the address: a demo can't reach the real one by mistake.
func (s *Server) Client() *http.Client { return &http.Client{Transport: inProcess{s}} }

type inProcess struct{ s *Server }

type recorder struct {
	head   http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header { return r.head }
func (r *recorder) WriteHeader(n int) {
	if r.status == 0 {
		r.status = n
	}
}

func (r *recorder) Write(b []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	return r.body.Write(b)
}

func (t inProcess) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	in := r.Clone(r.Context())
	if in.Body == nil {
		in.Body = http.NoBody
	}
	rec := &recorder{head: http.Header{}}
	t.s.ServeHTTP(rec, in)
	rec.WriteHeader(http.StatusOK)
	return &http.Response{StatusCode: rec.status, Status: http.StatusText(rec.status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: rec.head, Body: io.NopCloser(&rec.body), ContentLength: int64(rec.body.Len()), Request: r}, nil
}
