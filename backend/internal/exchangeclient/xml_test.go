package exchangeclient

import (
	"strings"
	"testing"
)

func TestEWSProtocolParsersAndOperationNames(t *testing.T) {
	operation := `<!-- <m:Wrong/> --><x:GetItem xmlns:x="urn:synthetic"><x:ItemId Id="sample"/></x:GetItem>`
	if OperationName(operation) != "GetItem" || OperationName("") != "unknown" {
		t.Fatal("operation name depends on prefix or comment text")
	}
	const response = `<s:Envelope xmlns:s="urn:soap"><s:Body><ResponseCode>NoError</ResponseCode><RootFolder><Items><Message><ItemId Id="synthetic-id"/><Subject>Вымышленное письмо</Subject><DateTimeReceived>2030-01-01T10:00:00Z</DateTimeReceived><From><Mailbox><EmailAddress>sender@example.test</EmailAddress></Mailbox></From></Message></Items></RootFolder></s:Body></s:Envelope>`
	root, err := ParseXMLReader(strings.NewReader(response))
	if err != nil || root.First("Subject").Text != "Вымышленное письмо" || len(root.All("Message")) != 1 || root.First("absent").Name != "" {
		t.Fatal("tree parser lost EWS data", err)
	}
	parsed, err := ParseMailResponse(strings.NewReader(response))
	if err != nil || !parsed.RootFolder || len(parsed.Codes) != 1 || parsed.Codes[0] != "NoError" || len(parsed.Messages) != 1 || parsed.Messages[0].ItemID.ID != "synthetic-id" {
		t.Fatal("diagnostic parser differs from server protocol", err)
	}
	if _, err := ParseXML([]byte(`<Envelope><Item>`)); err == nil {
		t.Fatal("truncated response accepted")
	}
	if _, err := ParseMailResponse(strings.NewReader(`<Envelope><Item>`)); err == nil {
		t.Fatal("truncated diagnostic response accepted")
	}
}
