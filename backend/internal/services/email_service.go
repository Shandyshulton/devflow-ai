package services

import (
	"bytes"
	"fmt"
	"html"
	"log"
	"mime/multipart"
	"net/smtp"
	"net/textproto"
	"strings"

	"github.com/devflow-ai/backend/internal/config"
)

// EmailService sends workspace invitation emails via SMTP (MIME multipart/alternative
// with plain text + inline-styled HTML) or logs the invite URL in local mode.
type EmailService struct {
	cfg *config.Config
}

func NewEmailService(cfg *config.Config) *EmailService {
	return &EmailService{cfg: cfg}
}

func (s *EmailService) SendWorkspaceInvitation(toEmail, workspaceName, role, inviterName, inviteURL string, projectNames []string) error {
	if s.cfg == nil || strings.TrimSpace(s.cfg.SMTPHost) == "" {
		log.Printf("[email] SMTP not configured (local mode). Invitation for %s to '%s' (%s): %s",
			toEmail, workspaceName, role, inviteURL)
		return nil
	}

	port := strings.TrimSpace(s.cfg.SMTPPort)
	if port == "" {
		port = "587"
	}
	from := strings.TrimSpace(s.cfg.SMTPFrom)
	if from == "" {
		from = "noreply@devflow.ai"
	}

	roleLabel := formatRoleLabel(role)
	subject := fmt.Sprintf(`[DevFlow AI] %s invited you to join "%s"`, inviterName, workspaceName)

	plainBody := buildInvitationPlainText(toEmail, workspaceName, roleLabel, inviterName, inviteURL, projectNames)
	htmlBody := buildInvitationHTML(toEmail, workspaceName, roleLabel, inviterName, inviteURL, projectNames)

	rawMsg, err := buildMultipartAlternativeMessage(from, toEmail, subject, plainBody, htmlBody)
	if err != nil {
		return err
	}

	addr := fmt.Sprintf("%s:%s", s.cfg.SMTPHost, port)
	var auth smtp.Auth
	if strings.TrimSpace(s.cfg.SMTPUser) != "" && strings.TrimSpace(s.cfg.SMTPPass) != "" {
		auth = smtp.PlainAuth("", s.cfg.SMTPUser, s.cfg.SMTPPass, s.cfg.SMTPHost)
	}

	if err := smtp.SendMail(addr, auth, from, []string{toEmail}, rawMsg); err != nil {
		log.Printf("[email] SMTP send failed (%v). Fallback invite link for %s: %s", err, toEmail, inviteURL)
		return err
	}

	log.Printf("[email] Sent HTML workspace invitation email to %s for '%s'", toEmail, workspaceName)
	return nil
}

func formatRoleLabel(role string) string {
	clean := strings.TrimSpace(strings.ToLower(role))
	if clean == "" {
		return "Member"
	}
	return strings.ToUpper(clean[:1]) + clean[1:]
}

func buildMultipartAlternativeMessage(from, to, subject, plainBody, htmlBody string) ([]byte, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	headers := fmt.Sprintf(
		"From: DevFlow AI <%s>\r\n"+
			"To: %s\r\n"+
			"Subject: %s\r\n"+
			"MIME-Version: 1.0\r\n"+
			"Content-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n",
		from, to, subject, mw.Boundary(),
	)
	buf.WriteString(headers)

	// Part 1: text/plain fallback
	plainHeader := textproto.MIMEHeader{}
	plainHeader.Set("Content-Type", "text/plain; charset=\"utf-8\"")
	plainHeader.Set("Content-Transfer-Encoding", "8bit")
	plainPart, err := mw.CreatePart(plainHeader)
	if err != nil {
		return nil, err
	}
	if _, err := plainPart.Write([]byte(plainBody)); err != nil {
		return nil, err
	}

	// Part 2: text/html
	htmlHeader := textproto.MIMEHeader{}
	htmlHeader.Set("Content-Type", "text/html; charset=\"utf-8\"")
	htmlHeader.Set("Content-Transfer-Encoding", "8bit")
	htmlPart, err := mw.CreatePart(htmlHeader)
	if err != nil {
		return nil, err
	}
	if _, err := htmlPart.Write([]byte(htmlBody)); err != nil {
		return nil, err
	}

	if err := mw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildInvitationPlainText(toEmail, workspaceName, roleLabel, inviterName, inviteURL string, projectNames []string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("You're invited to collaborate on DevFlow AI\n\n"))
	b.WriteString(fmt.Sprintf("%s has invited you to join the workspace \"%s\" on DevFlow AI as a %s.\n\n",
		inviterName, workspaceName, roleLabel))
	if len(projectNames) > 0 {
		b.WriteString("Assigned Projects:\n")
		for _, p := range projectNames {
			b.WriteString(fmt.Sprintf("  - %s\n", p))
		}
		b.WriteString("\n")
	}
	b.WriteString(fmt.Sprintf("Accept Invitation (valid for 7 days):\n%s\n\n", inviteURL))
	b.WriteString(fmt.Sprintf("Note: If you don't have a DevFlow AI account yet, you will be guided to register first using %s.\n\n", toEmail))
	b.WriteString("© 2026 DevFlow AI · This email was sent automatically.\n")
	return b.String()
}

func buildInvitationHTML(toEmail, workspaceName, roleLabel, inviterName, inviteURL string, projectNames []string) string {
	escInviter := html.EscapeString(inviterName)
	escWorkspace := html.EscapeString(workspaceName)
	escRole := html.EscapeString(roleLabel)
	escEmail := html.EscapeString(toEmail)
	escURL := html.EscapeString(inviteURL)

	var projectsSection string
	if len(projectNames) > 0 {
		var items strings.Builder
		for _, p := range projectNames {
			items.WriteString(fmt.Sprintf(
				`<li style="margin:4px 0;color:#334155;font-size:13px;line-height:1.5;">%s</li>`,
				html.EscapeString(p),
			))
		}
		projectsSection = fmt.Sprintf(`
                <tr>
                  <td style="padding:0 0 20px 0;">
                    <div style="background-color:#F8FAFC;border:1px solid #E2E8F0;border-radius:8px;padding:14px 16px;">
                      <div style="font-size:12px;font-weight:700;text-transform:uppercase;letter-spacing:0.04em;color:#475569;margin-bottom:6px;">
                        Assigned Projects
                      </div>
                      <ul style="margin:0;padding-left:18px;">
                        %s
                      </ul>
                    </div>
                  </td>
                </tr>`, items.String())
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Workspace Invitation - DevFlow AI</title>
</head>
<body style="margin:0;padding:0;background-color:#F8FAFC;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#0F172A;">
  <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" border="0" style="background-color:#F8FAFC;padding:32px 16px;">
    <tr>
      <td align="center">
        <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" border="0" style="max-width:560px;background-color:#FFFFFF;border:1px solid #E2E8F0;border-radius:12px;overflow:hidden;">
          <!-- Header -->
          <tr>
            <td style="padding:24px 32px;border-bottom:1px solid #E2E8F0;background-color:#FFFFFF;">
              <div style="font-size:20px;font-weight:800;letter-spacing:-0.02em;color:#0F172A;">
                DevFlow <span style="color:#4F46E5;">AI</span>
              </div>
              <div style="font-size:12px;color:#64748B;margin-top:4px;">
                AI-Powered Project &amp; Bug Management
              </div>
            </td>
          </tr>

          <!-- Main Body -->
          <tr>
            <td style="padding:32px;">
              <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" border="0">
                <tr>
                  <td style="padding:0 0 12px 0;">
                    <h1 style="margin:0;font-size:22px;font-weight:700;color:#0F172A;line-height:1.3;">
                      You're invited to collaborate
                    </h1>
                  </td>
                </tr>
                <tr>
                  <td style="padding:0 0 20px 0;font-size:15px;line-height:1.6;color:#334155;">
                    <strong style="color:#0F172A;">%s</strong> has invited you to join the workspace
                    <strong style="color:#0F172A;">%s</strong> on DevFlow AI as a
                    <span style="display:inline-block;padding:2px 10px;border-radius:999px;background-color:#EEF2FF;color:#4F46E5;font-size:12px;font-weight:700;border:1px solid #C7D2FE;vertical-align:middle;">%s</span>.
                  </td>
                </tr>
                %s
                <tr>
                  <td align="center" style="padding:4px 0 24px 0;">
                    <a href="%s" target="_blank" rel="noopener noreferrer" style="display:inline-block;background-color:#4F46E5;color:#FFFFFF;font-size:15px;font-weight:600;text-decoration:none;padding:13px 28px;border-radius:8px;">
                      Accept Invitation
                    </a>
                  </td>
                </tr>
                <tr>
                  <td style="padding:16px;background-color:#F8FAFC;border-radius:8px;border:1px solid #E2E8F0;font-size:13px;line-height:1.6;color:#475569;">
                    <div><strong>Expires in 7 days.</strong></div>
                    <div style="margin-top:4px;">
                      If you don't have a DevFlow AI account yet, you will be guided to register first using
                      <strong style="color:#0F172A;">%s</strong>.
                    </div>
                  </td>
                </tr>
                <tr>
                  <td style="padding:20px 0 0 0;font-size:12px;line-height:1.5;color:#64748B;word-break:break-all;">
                    If the button above doesn't work, copy and paste this link into your browser:<br />
                    <a href="%s" target="_blank" rel="noopener noreferrer" style="color:#4F46E5;text-decoration:underline;">%s</a>
                  </td>
                </tr>
              </table>
            </td>
          </tr>

          <!-- Footer -->
          <tr>
            <td style="padding:18px 32px;background-color:#F8FAFC;border-top:1px solid #E2E8F0;text-align:center;font-size:12px;color:#94A3B8;">
              &copy; 2026 DevFlow AI &middot; This email was sent automatically. Please do not reply.
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`,
		escInviter, escWorkspace, escRole, projectsSection, escURL, escEmail, escURL, escURL,
	)
}

// SendMentionNotification sends an async @mention email notification (or logs in local mode).
func (s *EmailService) SendMentionNotification(
	toEmail, actorName, projectName, entityType, entityCode, snippet, targetURL string,
) error {
	if s.cfg == nil || strings.TrimSpace(s.cfg.SMTPHost) == "" {
		log.Printf("[email] SMTP not configured (local mode). Mention notification for %s by %s on %s '%s': %s",
			toEmail, actorName, entityType, entityCode, targetURL)
		return nil
	}

	port := strings.TrimSpace(s.cfg.SMTPPort)
	if port == "" {
		port = "587"
	}
	from := strings.TrimSpace(s.cfg.SMTPFrom)
	if from == "" {
		from = "noreply@devflow.ai"
	}

	subject := fmt.Sprintf(`[DevFlow AI] %s mentioned you in %s (%s)`, actorName, entityCode, projectName)

	plainBody := fmt.Sprintf(
		"%s mentioned you in %s \"%s\" (Project: %s)\n\n\"%s\"\n\nView Discussion:\n%s\n\n© 2026 DevFlow AI\n",
		actorName, entityType, entityCode, projectName, snippet, targetURL,
	)

	escActor := html.EscapeString(actorName)
	escProj := html.EscapeString(projectName)
	escType := html.EscapeString(strings.ToUpper(entityType[:1]) + entityType[1:])
	escCode := html.EscapeString(entityCode)
	escSnippet := html.EscapeString(snippet)
	escURL := html.EscapeString(targetURL)

	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>You were mentioned - DevFlow AI</title>
</head>
<body style="margin:0;padding:0;background-color:#F8FAFC;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#0F172A;">
  <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" border="0" style="background-color:#F8FAFC;padding:32px 16px;">
    <tr>
      <td align="center">
        <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" border="0" style="max-width:560px;background-color:#FFFFFF;border:1px solid #E2E8F0;border-radius:12px;overflow:hidden;">
          <tr>
            <td style="padding:20px 28px;border-bottom:1px solid #E2E8F0;">
              <div style="font-size:18px;font-weight:800;color:#0F172A;">
                DevFlow <span style="color:#4F46E5;">AI</span>
              </div>
              <div style="font-size:12px;color:#64748B;margin-top:2px;">
                %s &middot; %s Notification
              </div>
            </td>
          </tr>
          <tr>
            <td style="padding:28px;">
              <p style="margin:0 0 16px 0;font-size:15px;line-height:1.6;color:#334155;">
                <strong style="color:#0F172A;">%s</strong> mentioned you in
                <strong style="color:#0F172A;">%s %s</strong>:
              </p>
              <div style="background-color:#F8FAFC;border-left:4px solid #4F46E5;border-radius:6px;padding:14px 16px;margin:0 0 24px 0;font-size:14px;line-height:1.6;color:#1E293B;">
                &ldquo;%s&rdquo;
              </div>
              <table role="presentation" cellspacing="0" cellpadding="0" border="0">
                <tr>
                  <td>
                    <a href="%s" target="_blank" rel="noopener noreferrer" style="display:inline-block;background-color:#4F46E5;color:#FFFFFF;font-size:14px;font-weight:600;text-decoration:none;padding:12px 24px;border-radius:8px;">
                      View Discussion
                    </a>
                  </td>
                </tr>
              </table>
            </td>
          </tr>
          <tr>
            <td style="padding:16px 28px;background-color:#F8FAFC;border-top:1px solid #E2E8F0;text-align:center;font-size:12px;color:#94A3B8;">
              &copy; 2026 DevFlow AI &middot; This email was sent automatically.
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`, escProj, escType, escActor, escType, escCode, escSnippet, escURL)

	rawMsg, err := buildMultipartAlternativeMessage(from, toEmail, subject, plainBody, htmlBody)
	if err != nil {
		return err
	}

	addr := fmt.Sprintf("%s:%s", s.cfg.SMTPHost, port)
	var auth smtp.Auth
	if strings.TrimSpace(s.cfg.SMTPUser) != "" && strings.TrimSpace(s.cfg.SMTPPass) != "" {
		auth = smtp.PlainAuth("", s.cfg.SMTPUser, s.cfg.SMTPPass, s.cfg.SMTPHost)
	}

	if err := smtp.SendMail(addr, auth, from, []string{toEmail}, rawMsg); err != nil {
		log.Printf("[email] SMTP mention notification failed (%v) for %s", err, toEmail)
		return err
	}
	return nil
}
