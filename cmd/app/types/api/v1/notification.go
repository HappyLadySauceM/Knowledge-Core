package v1

type MailSettings struct {
	Version     int64  `json:"Version"`
	Enabled     bool   `json:"Enabled"`
	Verify      bool   `json:"Verify"`
	Recovery    bool   `json:"Recovery"`
	Alerts      bool   `json:"Alerts"`
	ImplicitTLS bool   `json:"ImplicitTLS"`
	HasPassword bool   `json:"HasPassword"`
	Ready       bool   `json:"Ready"`
	Host        string `json:"Host"`
	Username    string `json:"Username"`
	Password    string `json:"Password"`
	From        string `json:"From"`
	Name        string `json:"Name"`
	Port        int    `json:"Port"`
}

type MailTestRequest struct {
	Settings MailSettings `json:"Settings"`
	To       string       `json:"To"`
}
