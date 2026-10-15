package exchangeclient

import (
	"encoding/xml"
	"errors"
	"io"
)

type MailResponse struct {
	Codes      []string
	RootFolder bool
	Messages   []MailMessage
}

type MailMessage struct {
	ItemID struct {
		ID string `xml:"Id,attr"`
	} `xml:"ItemId"`
	Subject string `xml:"Subject"`
	Date    string `xml:"DateTimeReceived"`
	From    struct {
		Mailbox struct {
			Address string `xml:"EmailAddress"`
		} `xml:"Mailbox"`
	} `xml:"From"`
}

func ParseMailResponse(body io.Reader) (MailResponse, error) {
	result := MailResponse{}
	decoder := xml.NewDecoder(body)
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return result, nil
		}
		if err != nil {
			return MailResponse{}, errors.New("invalid EWS XML response")
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "ResponseCode":
			var code string
			if err := decoder.DecodeElement(&code, &start); err != nil {
				return MailResponse{}, errors.New("invalid EWS response code")
			}
			result.Codes = append(result.Codes, code)
		case "RootFolder":
			result.RootFolder = true
		case "Message", "MeetingRequest", "MeetingResponse", "MeetingCancellation":
			var message MailMessage
			if err := decoder.DecodeElement(&message, &start); err != nil {
				return MailResponse{}, errors.New("invalid EWS message")
			}
			result.Messages = append(result.Messages, message)
		}
	}
}
