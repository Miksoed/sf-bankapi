package services

import (
	"crypto/tls"
	"fmt"

	"github.com/sirupsen/logrus"
	"gopkg.in/gomail.v2"
)

// MailService sends transactional email notifications via SMTP.
type MailService struct {
	host   string
	port   int
	user   string
	pass   string
	from   string
	logger *logrus.Logger
}

func NewMailService(host string, port int, user, pass, from string, logger *logrus.Logger) *MailService {
	return &MailService{
		host:   host,
		port:   port,
		user:   user,
		pass:   pass,
		from:   from,
		logger: logger,
	}
}

func (m *MailService) createMessage(to, subject, body string) *gomail.Message {
	msg := gomail.NewMessage()
	msg.SetHeader("From", m.from)
	msg.SetHeader("To", to)
	msg.SetHeader("Subject", subject)
	msg.SetBody("text/html", body)
	return msg
}

func (m *MailService) createDialer() *gomail.Dialer {
	d := gomail.NewDialer(m.host, m.port, m.user, m.pass)
	d.TLSConfig = &tls.Config{
		ServerName:         m.host,
		InsecureSkipVerify: false,
	}
	return d
}

func (m *MailService) send(msg *gomail.Message) error {
	d := m.createDialer()
	if err := d.DialAndSend(msg); err != nil {
		m.logger.WithError(err).Error("SMTP error")
		return fmt.Errorf("email sending failed: %w", err)
	}
	return nil
}

// SendPaymentNotification notifies a user that a payment was successfully processed.
func (m *MailService) SendPaymentNotification(userEmail string, amount float64) error {
	content := fmt.Sprintf(`
		<h1>Спасибо за оплату!</h1>
		<p>Сумма: <strong>%.2f RUB</strong></p>
		<small>Это автоматическое уведомление</small>
	`, amount)

	msg := m.createMessage(userEmail, "Платеж успешно проведен", content)
	if err := m.send(msg); err != nil {
		return err
	}

	m.logger.WithField("email", userEmail).Info("payment notification email sent")
	return nil
}

// SendPenaltyNotification notifies a user that a penalty was applied due to an overdue payment.
func (m *MailService) SendPenaltyNotification(userEmail string, penalty float64, totalDue float64) error {
	content := fmt.Sprintf(`
		<h1>Просроченный платеж</h1>
		<p>На вашем счету недостаточно средств для погашения платежа по кредиту.</p>
		<p>Начислен штраф: <strong>%.2f RUB</strong></p>
		<p>Итоговая сумма к оплате: <strong>%.2f RUB</strong></p>
		<small>Это автоматическое уведомление</small>
	`, penalty, totalDue)

	msg := m.createMessage(userEmail, "Просрочка платежа по кредиту", content)
	if err := m.send(msg); err != nil {
		return err
	}

	m.logger.WithField("email", userEmail).Info("penalty notification email sent")
	return nil
}

// SendRegistrationNotification welcomes a newly registered user.
func (m *MailService) SendRegistrationNotification(userEmail, username string) error {
	content := fmt.Sprintf(`
		<h1>Добро пожаловать, %s!</h1>
		<p>Ваш аккаунт успешно зарегистрирован.</p>
		<small>Это автоматическое уведомление</small>
	`, username)

	msg := m.createMessage(userEmail, "Регистрация прошла успешно", content)
	if err := m.send(msg); err != nil {
		return err
	}

	m.logger.WithField("email", userEmail).Info("registration notification email sent")
	return nil
}
