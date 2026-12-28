package ses

import "github.com/aws/aws-sdk-go-v2/service/sesv2"

type Mailer struct {
	client *sesv2.Client
	from   string
}
