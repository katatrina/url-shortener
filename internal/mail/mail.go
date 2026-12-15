// Package mail sends transactional emails.
package mail

type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}
