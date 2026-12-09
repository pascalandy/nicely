package client

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// attachmentDates compensates qpdf 12.4.2's JSON modificationdate bug.
// Evidence: intake experiment attachment-dates and TestLiveAttachments.
func attachmentDates(document map[string]json.RawMessage) error {
	raw, has := document["attachments"]
	if !has {
		return nil
	}
	var attachments map[string]map[string]json.RawMessage
	if err := json.Unmarshal(raw, &attachments); err != nil {
		return err
	}
	if len(attachments) == 0 {
		return nil
	}
	var tables []json.RawMessage
	if json.Unmarshal(document["qpdf"], &tables) != nil || len(tables) != 2 {
		return errors.New("qpdf object table")
	}
	var objects map[string]struct {
		Value  json.RawMessage `json:"value"`
		Stream *struct {
			Dict map[string]json.RawMessage `json:"dict"`
		} `json:"stream"`
	}
	if err := json.Unmarshal(tables[1], &objects); err != nil {
		return err
	}
	for _, attachment := range attachments {
		var fileSpec string
		var streams map[string]map[string]json.RawMessage
		if json.Unmarshal(attachment["filespec"], &fileSpec) != nil || fileSpec == "" || json.Unmarshal(attachment["streams"], &streams) != nil || streams == nil {
			return errors.New("qpdf attachment fields")
		}
		var spec map[string]json.RawMessage
		if json.Unmarshal(objects["obj:"+fileSpec].Value, &spec) != nil || spec == nil {
			return errors.New("qpdf filespec dictionary")
		}
		var refs map[string]string
		if json.Unmarshal(spec["/EF"], &refs) != nil {
			return errors.New("qpdf embedded file references")
		}
		for key, stream := range streams {
			if stream == nil {
				return errors.New("qpdf attachment stream fields")
			}
			object, ok := objects["obj:"+refs[key]]
			if !ok || object.Stream == nil || object.Stream.Dict == nil {
				return errors.New("qpdf embedded stream")
			}
			var params map[string]json.RawMessage
			if raw, ok := object.Stream.Dict["/Params"]; ok {
				if err := json.Unmarshal(raw, &params); err != nil {
					return err
				}
			}
			date, err := pdfDate(params["/ModDate"])
			if err != nil {
				return err
			}
			stream["modificationdate"], err = json.Marshal(date)
			if err != nil {
				return err
			}
		}
		encoded, err := json.Marshal(streams)
		if err != nil {
			return err
		}
		attachment["streams"] = encoded
	}
	encoded, err := json.Marshal(attachments)
	if err != nil {
		return err
	}
	document["attachments"] = encoded
	return nil
}

// pdfDate converts the PDF date stored in qpdf JSON, preserving its timezone.
func pdfDate(raw json.RawMessage) (*string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	if text, ok := strings.CutPrefix(value, "u:"); ok {
		value = text
	} else if text, ok := strings.CutPrefix(value, "b:"); ok {
		data, err := hex.DecodeString(text)
		if err != nil {
			return nil, err
		}
		value = string(data)
	} else {
		return nil, errors.New("qpdf date string")
	}
	value, ok := strings.CutPrefix(value, "D:")
	if !ok {
		return nil, errors.New("PDF date prefix")
	}
	end := 0
	for end < len(value) && value[end] >= '0' && value[end] <= '9' {
		end++
	}
	if end < 4 || end > 14 || end%2 != 0 {
		return nil, errors.New("PDF date digits")
	}
	digits := value[:end] + "0101000000"[end-4:]
	zone := strings.ReplaceAll(value[end:], "'", "")
	if zone == "" || zone == "Z" {
		zone = "+0000"
	}
	if len(zone) == 3 {
		zone += "00"
	}
	parsed, err := time.Parse("20060102150405-0700", digits+zone)
	if err != nil {
		return nil, err
	}
	iso := parsed.Format(time.RFC3339)
	return &iso, nil
}
