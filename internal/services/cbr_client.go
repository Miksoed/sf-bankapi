package services

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/beevik/etree"
	"github.com/sirupsen/logrus"
)

// CBRClient fetches the current key rate from the Central Bank of Russia's
// SOAP web service and applies the bank's margin on top of it.
type CBRClient struct {
	endpoint string
	margin   float64
	client   *http.Client
	logger   *logrus.Logger
}

func NewCBRClient(margin float64, logger *logrus.Logger) *CBRClient {
	return &CBRClient{
		endpoint: "https://www.cbr.ru/DailyInfoWebServ/DailyInfo.asmx",
		margin:   margin,
		client:   &http.Client{Timeout: 10 * time.Second},
		logger:   logger,
	}
}

// GetRate fetches the latest CBR key rate (over the past 30 days) and
// returns it with the configured bank margin added on top, e.g. if the
// key rate is 16% and the margin is 5 percentage points, this returns 21.
func (c *CBRClient) GetRate() (float64, error) {
	soapRequest := c.buildSOAPRequest()

	rawBody, err := c.sendRequest(soapRequest)
	if err != nil {
		return 0, err
	}

	rate, err := c.parseXMLResponse(rawBody)
	if err != nil {
		return 0, err
	}

	return rate + c.margin, nil
}

func (c *CBRClient) buildSOAPRequest() string {
	fromDate := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	toDate := time.Now().Format("2006-01-02")
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
        <soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope">
            <soap12:Body>
                <KeyRate xmlns="http://web.cbr.ru/">
                    <fromDate>%s</fromDate>
                    <ToDate>%s</ToDate>
                </KeyRate>
            </soap12:Body>
        </soap12:Envelope>`, fromDate, toDate)
}

func (c *CBRClient) sendRequest(soapRequest string) ([]byte, error) {
	req, err := http.NewRequest(
		"POST",
		c.endpoint,
		bytes.NewBuffer([]byte(soapRequest)),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	req.Header.Set("SOAPAction", "http://web.cbr.ru/KeyRate")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ошибка запроса к ЦБ РФ: %w", err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения ответа от ЦБ РФ: %w", err)
	}

	return rawBody, nil
}

func (c *CBRClient) parseXMLResponse(rawBody []byte) (float64, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(rawBody); err != nil {
		return 0, fmt.Errorf("ошибка парсинга XML от ЦБ РФ: %w", err)
	}

	krElements := doc.FindElements("//diffgram/KeyRate/KR")
	if len(krElements) == 0 {
		return 0, errors.New("данные по ключевой ставке не найдены")
	}

	latestKR := krElements[0]
	rateElement := latestKR.FindElement("./Rate")
	if rateElement == nil {
		return 0, errors.New("тег Rate отсутствует в ответе ЦБ РФ")
	}

	rateStr := rateElement.Text()
	var rate float64
	if _, err := fmt.Sscanf(rateStr, "%f", &rate); err != nil {
		return 0, fmt.Errorf("ошибка конвертации ставки: %w", err)
	}

	return rate, nil
}

// GetRateOrFallback fetches the CBR rate, falling back to a default value
// (with margin applied) and logging a warning if the request fails. This is
// used by the credit service so that loan issuance does not hard-fail when
// the external CBR service is unavailable.
func (c *CBRClient) GetRateOrFallback(fallback float64) float64 {
	rate, err := c.GetRate()
	if err != nil {
		c.logger.WithError(err).Warn("failed to fetch CBR key rate, using fallback rate")
		return fallback + c.margin
	}
	return rate
}
