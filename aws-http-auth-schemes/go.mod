module github.com/aws/smithy-go/aws-http-auth-schemes

go 1.25

require (
	github.com/aws/smithy-go v1.32.1
	github.com/aws/smithy-go/aws-http-auth v1.2.3
)

replace github.com/aws/smithy-go => ..

replace github.com/aws/smithy-go/aws-http-auth => ../aws-http-auth
