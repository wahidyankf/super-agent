package outlinestub

import (
	"net/http"
	"strings"
)

// The synthetic attachment the stub serves. One fixed ID names it, so a test needs no fixture file.
const (
	attachmentID   = "a7a7a7a7-0000-4000-8000-000000000001"
	attachmentBody = "Synthetic attachment body"
	// filePrefix is the route of an attachment's bytes, the address attachments.redirect points at.
	filePrefix = "/files/"
	// fileMethod names the file route in the recorded requests, since it is not an Outline method.
	fileMethod = "attachments.file"

	// The JSON keys and the header that the replies name, each written once.
	keyData           = "data"
	keyAttachment     = "attachment"
	headerContentType = "Content-Type"
)

// attachmentState holds what a test changes about the attachment flows. The zero value is the default: the upload address
// and the file address name the stub's own host.
type attachmentState struct {
	// redirect, when set, is the Location that attachments.redirect answers with.
	redirect string
	// uploadHost, when set, is the host of the upload address that attachments.create answers with.
	uploadHost string
}

// methodOf returns the method a request path names: an Outline method under the API prefix, the file route, or empty for
// any other path.
func methodOf(path string) string {
	switch {
	case strings.HasPrefix(path, apiPrefix):
		return strings.TrimPrefix(path, apiPrefix)
	case strings.HasPrefix(path, filePrefix):
		return fileMethod
	}
	return ""
}

// requestInput reads the request that the reply is decided from. An upload carries a multipart body that the stub never
// reads. A redirect names its attachment in the query, and a file names it in the path.
func requestInput(req *http.Request, method string) (requestBody, map[string]any, error) {
	switch method {
	case "attachments.upload":
		return requestBody{}, nil, nil
	case "attachments.redirect":
		return requestBody{ID: req.URL.Query().Get("id")}, nil, nil
	case fileMethod:
		return requestBody{ID: strings.TrimPrefix(req.URL.Path, filePrefix)}, nil, nil
	}
	return readBody(req)
}

// attachmentReply answers the attachment methods and the file route. It reports false for any other request, and for one
// whose answer a test has replaced with SetReply or removed with SetUnoffered, so those answers still win.
func (sn snapshot) attachmentReply(item call) (reply, bool) {
	if sn.unoffered[item.method] {
		return reply{}, false
	}
	if _, fixed := sn.replies[item.method]; fixed {
		return reply{}, false
	}
	return sn.attachmentRoute(item)
}

// attachmentRoute answers one attachment request by its method and its verb. It reports false for any other request.
func (sn snapshot) attachmentRoute(item call) (reply, bool) {
	switch {
	case item.method == "attachments.create" && item.httpMethod == http.MethodPost && item.bodyErr == nil:
		return sn.createAttachment(item.host), true
	case item.method == "attachments.redirect" && item.httpMethod == http.MethodGet:
		return sn.redirectAttachment(item.host, item.in.ID), true
	case item.method == "attachments.upload" && item.httpMethod == http.MethodPost:
		return reply{status: http.StatusNoContent}, true
	case item.method == fileMethod && item.httpMethod == http.MethodGet:
		return sn.fileAttachment(item.in.ID), true
	}
	return reply{}, false
}

// createAttachment answers attachments.create with the upload address, the form, and the attachment's ID. The upload
// address names the test's host when one is set, and the stub's own host otherwise.
func (sn snapshot) createAttachment(host string) reply {
	if sn.attach.uploadHost != "" {
		host = sn.attach.uploadHost
	}
	return jsonReply(http.StatusOK, map[string]any{keyData: map[string]any{
		"uploadUrl":   "https://" + host + apiPrefix + "attachments.upload",
		"form":        map[string]string{"key": "synthetic/" + attachmentID, headerContentType: "application/octet-stream"},
		keyAttachment: map[string]any{"id": attachmentID},
	}}, nil)
}

// redirectAttachment answers attachments.redirect with a 302 to the file. The Location is the test's address when one is
// set, and the stub's own file route otherwise. An unknown ID is not found.
func (sn snapshot) redirectAttachment(host, id string) reply {
	if id != attachmentID {
		return errorReply(http.StatusNotFound)
	}
	location := "https://" + host + filePrefix + attachmentID
	if sn.attach.redirect != "" {
		location = sn.attach.redirect
	}
	return reply{status: http.StatusFound, header: http.Header{"Location": []string{location}}}
}

// fileAttachment answers the file route with the synthetic bytes. An unknown ID is not found.
func (sn snapshot) fileAttachment(id string) reply {
	if id != attachmentID {
		return errorReply(http.StatusNotFound)
	}
	return reply{
		status: http.StatusOK,
		header: http.Header{headerContentType: []string{"application/octet-stream"}},
		body:   []byte(attachmentBody),
	}
}

// SetAttachmentRedirect makes attachments.redirect answer with location as its Location. An empty location restores the
// stub's own file address. It is safe for concurrent use.
func (s *Stub) SetAttachmentRedirect(location string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attach.redirect = location
}

// SetAttachmentUploadHost makes attachments.create name host in its upload address. An empty host restores the stub's own
// host. It is safe for concurrent use.
func (s *Stub) SetAttachmentUploadHost(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attach.uploadHost = host
}
