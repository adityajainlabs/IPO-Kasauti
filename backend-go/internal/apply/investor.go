package apply

import (
	"regexp"
	"strings"
)

// Investor: NSE add ke investor fields. Sirf encrypt hokar (investor_enc) DB me jaata hai.
// Kabhi log/print nahi: String "****".
type Investor struct {
	PAN         string `json:"pan"`
	Depository  string `json:"depository"`
	DPID        string `json:"dp_id,omitempty"`
	ClientBenID string `json:"client_ben_id"`
	UPI         string `json:"upi"`
	ClientName  string `json:"client_name,omitempty"`
}

func (Investor) String() string   { return "****" }
func (Investor) GoString() string { return "****" }

var (
	panRe        = regexp.MustCompile(`^[A-Z]{5}[0-9]{4}[A-Z]$`)
	nsdlDPRe     = regexp.MustCompile(`^IN[0-9]{6}$`)
	nsdlBenRe    = regexp.MustCompile(`^[0-9]{8}$`)
	cdslBenRe    = regexp.MustCompile(`^[0-9]{16}$`)
	upiRe        = regexp.MustCompile(`^[A-Za-z0-9._-]{2,40}@[A-Za-z][A-Za-z0-9]{1,19}$`)
	clientNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z .']{0,49}$`)
)

// normalise: khali jagah hatao, PAN/DP upper case. Value badalti nahi.
func (in Investor) normalise() Investor {
	in.PAN = strings.ToUpper(strings.TrimSpace(in.PAN))
	in.Depository = strings.ToUpper(strings.TrimSpace(in.Depository))
	in.DPID = strings.ToUpper(strings.TrimSpace(in.DPID))
	in.ClientBenID = strings.TrimSpace(in.ClientBenID)
	in.UPI = strings.TrimSpace(in.UPI)
	in.ClientName = strings.Join(strings.Fields(in.ClientName), " ")
	return in
}

// validate: galat fields ke naam (value kabhi nahi).
func (in Investor) validate() []FieldError {
	var errs []FieldError
	add := func(field, code string) { errs = append(errs, FieldError{Field: "investor." + field, Code: code}) }
	if !panRe.MatchString(in.PAN) {
		add("pan", "invalid_pan")
	} else if in.PAN[3] != 'P' {
		add("pan", "pan_not_individual") // sirf IND: 4th akshar P
	}
	switch in.Depository {
	case "NSDL":
		if !nsdlDPRe.MatchString(in.DPID) {
			add("dp_id", "invalid_dp_id")
		}
		if !nsdlBenRe.MatchString(in.ClientBenID) {
			add("client_ben_id", "invalid_client_ben_id")
		}
	case "CDSL":
		if in.DPID != "" {
			add("dp_id", "not_allowed_for_cdsl")
		}
		if !cdslBenRe.MatchString(in.ClientBenID) {
			add("client_ben_id", "invalid_client_ben_id")
		}
	default:
		add("depository", "invalid_depository")
	}
	if len(in.UPI) > 45 || !upiRe.MatchString(in.UPI) {
		add("upi", "invalid_upi")
	}
	if in.ClientName != "" && !clientNameRe.MatchString(in.ClientName) {
		add("client_name", "invalid_client_name")
	}
	return errs
}

// maskPAN: XXXXXX + aakhri 4 (10 akshar).
func maskPAN(last4 string) string { return "XXXXXX" + last4 }

// maskUPI: "ab***@okhdfc".
func maskUPI(upi string) string {
	at := strings.LastIndexByte(upi, '@')
	if at < 2 {
		return "***"
	}
	return upi[:2] + "***" + upi[at:]
}
