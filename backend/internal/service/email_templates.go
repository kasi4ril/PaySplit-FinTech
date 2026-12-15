package service

import (
	"fmt"
	"html"

	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

// Email templates live here so every transactional message shares one visual
// shell and escaping strategy. Keep HTML inline: transactional providers all
// accept it and it avoids a template dependency for four messages.

const emailShell = `<!doctype html>
<html><body style="margin:0;padding:0;background:#f4f7fb;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="background:#f4f7fb;padding:32px 16px;">
<tr><td align="center">
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="max-width:520px;background:#ffffff;border-radius:16px;padding:32px;">
<tr><td>
<div style="width:40px;height:40px;border-radius:12px;background:#1D8BF1;margin-bottom:20px;"></div>
%s
<p style="margin:28px 0 0;font-size:12px;color:#94a3b8;">PaySplit keeps a precise record of every movement in your salary account.</p>
</td></tr>
</table>
</td></tr>
</table>
</body></html>`

func withShell(inner string) string {
	return fmt.Sprintf(emailShell, inner)
}

// VerificationEmail delivers the six-digit code used to verify an account, and
// still carries the deep link for clients that prefer one click.
func VerificationEmail(toName, toEmail, code, link string) ports.EmailMessage {
	name := html.EscapeString(toName)
	digits := html.EscapeString(code)
	href := html.EscapeString(link)

	inner := fmt.Sprintf(`
<h1 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Verify your email</h1>
<p style="margin:0;font-size:14px;line-height:1.6;color:#475569;">Hi %s, use the code below to finish setting up your PaySplit account. It expires in 10 minutes.</p>
<div style="margin:24px 0;padding:18px;border-radius:12px;background:#f2f8ff;text-align:center;">
<span style="font-size:30px;letter-spacing:10px;font-weight:700;color:#0f172a;">%s</span>
</div>
<p style="margin:0;font-size:13px;line-height:1.6;color:#475569;">Or <a href="%s" style="color:#1D8BF1;font-weight:600;">verify with one click</a>.</p>
<p style="margin:16px 0 0;font-size:12px;line-height:1.6;color:#94a3b8;">If you did not create a PaySplit account, you can ignore this email.</p>`, name, digits, href)

	return ports.EmailMessage{
		ToEmail: toEmail,
		ToName:  toName,
		Subject: "Your PaySplit verification code",
		HTML:    withShell(inner),
		Text:    fmt.Sprintf("Hi %s, your PaySplit verification code is %s. It expires in 10 minutes. Verify: %s", toName, code, link),
	}
}

// KycResultEmail reports the outcome of an identity check.
func KycResultEmail(toName, toEmail, outcome, detail string) ports.EmailMessage {
	name := html.EscapeString(toName)
	headline := html.EscapeString(outcome)
	body := html.EscapeString(detail)

	inner := fmt.Sprintf(`
<h1 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Identity verification %s</h1>
<p style="margin:0;font-size:14px;line-height:1.6;color:#475569;">Hi %s, %s</p>`, headline, name, body)

	return ports.EmailMessage{
		ToEmail: toEmail,
		ToName:  toName,
		Subject: "PaySplit verification " + headline,
		HTML:    withShell(inner),
		Text:    fmt.Sprintf("Hi %s, identity verification %s. %s", toName, outcome, detail),
	}
}

// SplitReceiptEmail summarises a completed salary split run.
func SplitReceiptEmail(toName, toEmail string, allocatedKobo, remainingKobo int64, status string) ports.EmailMessage {
	name := html.EscapeString(toName)
	st := html.EscapeString(status)

	inner := fmt.Sprintf(`
<h1 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Your salary split ran</h1>
<p style="margin:0;font-size:14px;line-height:1.6;color:#475569;">Hi %s, we processed your split rules automatically.</p>
<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="margin:20px 0;">
<tr><td style="padding:10px 0;font-size:13px;color:#64748b;">Allocated</td><td align="right" style="padding:10px 0;font-size:13px;font-weight:600;color:#0f172a;">%s</td></tr>
<tr><td style="padding:10px 0;font-size:13px;color:#64748b;border-top:1px solid #e2e8f0;">Remaining in salary account</td><td align="right" style="padding:10px 0;font-size:13px;font-weight:600;color:#0f172a;border-top:1px solid #e2e8f0;">%s</td></tr>
<tr><td style="padding:10px 0;font-size:13px;color:#64748b;border-top:1px solid #e2e8f0;">Status</td><td align="right" style="padding:10px 0;font-size:13px;font-weight:600;color:#0f172a;border-top:1px solid #e2e8f0;">%s</td></tr>
</table>`, name, formatKobo(allocatedKobo), formatKobo(remainingKobo), st)

	return ports.EmailMessage{
		ToEmail: toEmail,
		ToName:  toName,
		Subject: "PaySplit: your salary split receipt",
		HTML:    withShell(inner),
		Text:    fmt.Sprintf("Hi %s, allocated %s, remaining %s, status %s.", toName, formatKobo(allocatedKobo), formatKobo(remainingKobo), status),
	}
}

// UpcomingSplitEmail is a date-based reminder. It deliberately does not promise
// that a split will run: automatic execution still waits for a confirmed salary.
func UpcomingSplitEmail(toName, toEmail, expectedDate string) ports.EmailMessage {
	name := html.EscapeString(toName)
	date := html.EscapeString(expectedDate)

	inner := fmt.Sprintf(`
<h1 style="margin:0 0 8px;font-size:20px;color:#0f172a;">Salary expected soon</h1>
<p style="margin:0;font-size:14px;line-height:1.6;color:#475569;">Hi %s, you told us to expect your salary around <strong>%s</strong>. Once your salary lands in your PaySplit account, we will run your active split rules automatically.</p>
<p style="margin:16px 0 0;font-size:12px;line-height:1.6;color:#94a3b8;">This reminder is based on your expected date. No money moves until your salary is confirmed.</p>`, name, date)

	return ports.EmailMessage{
		ToEmail: toEmail,
		ToName:  toName,
		Subject: "PaySplit: your salary is expected soon",
		HTML:    withShell(inner),
		Text:    fmt.Sprintf("Hi %s, your salary is expected around %s. Your split rules run automatically once it is confirmed.", toName, expectedDate),
	}
}

// formatKobo renders integer minor units as NGN with two decimals. Never use
// floats for money anywhere else in this codebase; this is display only.
func formatKobo(kobo int64) string {
	neg := ""
	if kobo < 0 {
		neg = "-"
		kobo = -kobo
	}
	whole := kobo / 100
	frac := kobo % 100
	return fmt.Sprintf("%sNGN %d.%02d", neg, whole, frac)
}
