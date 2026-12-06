package requests

type CreateStoreRequest struct {
	Name         string   `json:"storeName"`
	Description  string   `json:"description"`
	Number       string   `json:"number"`
	Logo         []string `json:"logo"`
	FacebookURL  string   `json:"facebookurl"`
	InstaURL     string   `json:"instaurl"`
	MapLink      string   `json:"maplink"`
	BannerImages []string `json:"bannerimages"`
	Slug         string   `json:"slug"`
	Address      string   `json:"address"`
	UpiId        string   `json:"upiId"`
	UpiName      string   `json:"upiName"`
	CodEnabled   *bool    `json:"codEnabled"`
}

type UpdateStoreRequest struct {
	Name           string   `json:"storeName"`
	Description    string   `json:"description"`
	Number         string   `json:"number"`
	Logo           []string `json:"logo"`
	FacebookURL    string   `json:"facebookurl"`
	InstaURL       string   `json:"instaurl"`
	MapLink        string   `json:"maplink"`
	BannerImages   []string `json:"bannerimages"`
	Slug           string   `json:"slug"`
	StoreTemplate  string   `json:"store_template"`
	ThemeColor     *string  `json:"themeColor"`
	ThemeAccent    *string  `json:"themeAccent"`
	ThemeSurface   *string  `json:"themeSurface"`

	DeliveryCharge        *float64 `json:"deliveryCharge"`
	FreeDeliveryEnabled   *bool    `json:"freeDeliveryEnabled"`
	FreeDeliveryThreshold *float64 `json:"freeDeliveryThreshold"`
	CodEnabled            *bool    `json:"codEnabled"`

	UpiId          string   `json:"upiId"`
	UpiName        string   `json:"upiName"`
	PrivacyPolicy  string   `json:"privacyPolicy"`
	TermsConditions string  `json:"termsConditions"`
}