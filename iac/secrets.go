package main

import (
	"encoding/json"

	"github.com/pulumi/pulumi-aws/sdk/v6/go/aws/secretsmanager"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type gatewaySecretsInput struct {
	OpenpayMerchantID    string
	OpenpayPrivateKey    pulumi.StringOutput
	OpenpayWebhookSecret pulumi.StringOutput
	WompiPublicKey       string
	WompiPrivateKey      pulumi.StringOutput
	WompiEventsSecret    pulumi.StringOutput
}

type secretsOutputs struct {
	DatabaseURLSecretArn pulumi.StringOutput
	GatewaysSecretArn    pulumi.StringOutput
}

// createSecrets provisions AWS Secrets Manager entries that replace an internal
// HashiCorp Vault server while keeping the Go service 100% 12-Factor (env vars only).
func createSecrets(
	ctx *pulumi.Context,
	namePrefix string,
	dbURL pulumi.StringOutput,
	gw gatewaySecretsInput,
	tags pulumi.StringMap,
) (*secretsOutputs, error) {
	dbSecret, err := secretsmanager.NewSecret(ctx, namePrefix+"-db-url-secret", &secretsmanager.SecretArgs{
		NamePrefix:             pulumi.String(namePrefix + "/database-url-"),
		Description:            pulumi.String("PostgreSQL connection URL for Regional Payments Hub"),
		RecoveryWindowInDays:   pulumi.Int(0),
		Tags:                   mergeTags(tags, "Name", namePrefix+"-db-url-secret"),
	})
	if err != nil {
		return nil, err
	}

	if _, err := secretsmanager.NewSecretVersion(ctx, namePrefix+"-db-url-version", &secretsmanager.SecretVersionArgs{
		SecretId:     dbSecret.ID(),
		SecretString: dbURL,
	}); err != nil {
		return nil, err
	}

	gwSecret, err := secretsmanager.NewSecret(ctx, namePrefix+"-gateways-secret", &secretsmanager.SecretArgs{
		NamePrefix:           pulumi.String(namePrefix + "/gateways-"),
		Description:          pulumi.String("Openpay MX and Wompi CO credentials for Regional Payments Hub"),
		RecoveryWindowInDays: pulumi.Int(0),
		Tags:                 mergeTags(tags, "Name", namePrefix+"-gateways-secret"),
	})
	if err != nil {
		return nil, err
	}

	gwPayload := pulumi.All(
		gw.OpenpayPrivateKey,
		gw.OpenpayWebhookSecret,
		gw.WompiPrivateKey,
		gw.WompiEventsSecret,
	).ApplyT(func(args []any) (string, error) {
		payload := map[string]string{
			"OPENPAY_MERCHANT_ID":    gw.OpenpayMerchantID,
			"OPENPAY_PRIVATE_KEY":    args[0].(string),
			"OPENPAY_WEBHOOK_SECRET": args[1].(string),
			"WOMPI_PUBLIC_KEY":       gw.WompiPublicKey,
			"WOMPI_PRIVATE_KEY":      args[2].(string),
			"WOMPI_EVENTS_SECRET":    args[3].(string),
		}
		raw, err := json.Marshal(payload)
		return string(raw), err
	}).(pulumi.StringOutput)

	if _, err := secretsmanager.NewSecretVersion(ctx, namePrefix+"-gateways-version", &secretsmanager.SecretVersionArgs{
		SecretId:     gwSecret.ID(),
		SecretString: pulumi.ToSecret(gwPayload).(pulumi.StringOutput),
	}); err != nil {
		return nil, err
	}

	return &secretsOutputs{
		DatabaseURLSecretArn: dbSecret.Arn,
		GatewaysSecretArn:    gwSecret.Arn,
	}, nil
}
