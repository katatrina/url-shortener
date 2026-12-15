package auth

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	htmltemplate "html/template"
	texttemplate "text/template"

	"github.com/katatrina/url-shortener/internal/mail"
)

// Mailer sends a mail. An error means the mail was not handed off to the provider.
type Mailer interface {
	Send(ctx context.Context, msg mail.Message) error
}

//go:embed templates
var mailTemplateFS embed.FS

var (
	signupCodeHTMLTemplate = htmltemplate.Must(htmltemplate.ParseFS(mailTemplateFS, "templates/signup_code.html"))
	signupCodeTextTemplate = texttemplate.Must(texttemplate.ParseFS(mailTemplateFS, "templates/signup_code.txt"))
)

type signupCodeMailData struct {
	Code    string
	Minutes int
}

func NewSendSignupCodeMessage(email, code string) (mail.Message, error) {
	data := signupCodeMailData{
		Code:    code,
		Minutes: int(OTPCodePurposeSignup.TTL().Minutes()),
	}

	var html, text bytes.Buffer
	if err := signupCodeHTMLTemplate.Execute(&html, data); err != nil {
		return mail.Message{}, fmt.Errorf("render signup code html: %w", err)
	}
	if err := signupCodeTextTemplate.Execute(&text, data); err != nil {
		return mail.Message{}, fmt.Errorf("render signup code text: %w", err)
	}

	return mail.Message{
		To:      email,
		Subject: code + " là mã xác thực tài khoản Tinyl của bạn",
		Text:    text.String(),
		HTML:    html.String(),
	}, nil
}
