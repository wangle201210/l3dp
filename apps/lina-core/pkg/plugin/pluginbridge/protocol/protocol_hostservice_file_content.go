// This file defines the bounded content projection shared by the self-file SDK and host dispatcher.

package protocol

// HostServiceFileContentResponse carries bytes and safe response metadata, never provider paths or credentials.
type HostServiceFileContentResponse struct {
	Body        []byte `json:"body"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
}
