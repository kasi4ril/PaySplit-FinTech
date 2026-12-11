package ports

import "context"

type EmailMessage struct {
	ToEmail string
	ToName  string
	Subject string
	HTML    string
	Text    string
}

// EmailSender isolates SMTP / API email providers (ZeptoMail, Resend, Postmark).
type EmailSender interface {
	Send(ctx context.Context, msg EmailMessage) error
}
