package main

import (
	"fmt"

	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

func main() {
	pulumi.Run(func(ctx *pulumi.Context) error {
		cfg := config.New(ctx, "")

		env := getStringOrDefault(cfg, "environment", ctx.Stack())
		gatewayMode := getStringOrDefault(cfg, "gatewayMode", "mock")
		imageTag := getStringOrDefault(cfg, "imageTag", "latest")
		desiredCount := cfg.GetInt("desiredCount")
		if desiredCount <= 0 {
			desiredCount = 1
		}

		namePrefix := fmt.Sprintf("payments-hub-%s", env)
		baseTags := pulumi.StringMap{
			"Project":     pulumi.String("regional-payments-hub"),
			"Environment": pulumi.String(env),
			"ManagedBy":   pulumi.String("pulumi"),
		}

		dbPassword := getSecretOrDefault(cfg, "dbPassword", "change-me-via-pulumi-secret")
		gwSecrets := gatewaySecretsInput{
			OpenpayMerchantID:    getStringOrDefault(cfg, "openpayMerchantId", "mock_merchant_mx"),
			OpenpayPrivateKey:    getSecretOrDefault(cfg, "openpayPrivateKey", "sk_mock_openpay_private_key"),
			OpenpayWebhookSecret: getSecretOrDefault(cfg, "openpayWebhookSecret", "whsec_mock_openpay"),
			WompiPublicKey:       getStringOrDefault(cfg, "wompiPublicKey", "pub_test_mock_wompi"),
			WompiPrivateKey:      getSecretOrDefault(cfg, "wompiPrivateKey", "prv_test_mock_wompi"),
			WompiEventsSecret:    getSecretOrDefault(cfg, "wompiEventsSecret", "test_events_mock_wompi"),
		}

		net, err := createNetwork(ctx, namePrefix, baseTags)
		if err != nil {
			return err
		}

		db, err := createDatabase(ctx, namePrefix, env, net, dbPassword, baseTags)
		if err != nil {
			return err
		}

		sec, err := createSecrets(ctx, namePrefix, db.DatabaseURL, gwSecrets, baseTags)
		if err != nil {
			return err
		}

		comp, err := createCompute(ctx, namePrefix, computeConfig{
			Environment:  env,
			GatewayMode:  gatewayMode,
			DesiredCount: desiredCount,
			ImageTag:     imageTag,
		}, net, sec, baseTags)
		if err != nil {
			return err
		}

		ctx.Export("environment", pulumi.String(env))
		ctx.Export("ecrRepoUrl", comp.EcrRepoURL)
		ctx.Export("albDnsName", comp.AlbDNSName)
		ctx.Export("apiBaseUrl", pulumi.Sprintf("http://%s", comp.AlbDNSName))
		ctx.Export("ecsClusterName", comp.ClusterName)
		ctx.Export("ecsServiceName", comp.ServiceName)
		ctx.Export("rdsEndpoint", db.Endpoint)

		return nil
	})
}

func getStringOrDefault(cfg *config.Config, key, fallback string) string {
	if val := cfg.Get(key); val != "" {
		return val
	}
	return fallback
}

func getSecretOrDefault(cfg *config.Config, key, fallback string) pulumi.StringOutput {
	return cfg.GetSecret(key).ApplyT(func(val string) string {
		if val == "" {
			return fallback
		}
		return val
	}).(pulumi.StringOutput)
}

func mergeTags(base pulumi.StringMap, key, value string) pulumi.StringMap {
	out := pulumi.StringMap{}
	for k, v := range base {
		out[k] = v
	}
	out[key] = pulumi.String(value)
	return out
}
