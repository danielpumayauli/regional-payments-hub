package main

import (
	"encoding/json"
	"fmt"

	"github.com/pulumi/pulumi-aws/sdk/v6/go/aws"
	"github.com/pulumi/pulumi-aws/sdk/v6/go/aws/cloudwatch"
	"github.com/pulumi/pulumi-aws/sdk/v6/go/aws/ecr"
	"github.com/pulumi/pulumi-aws/sdk/v6/go/aws/ecs"
	"github.com/pulumi/pulumi-aws/sdk/v6/go/aws/iam"
	"github.com/pulumi/pulumi-aws/sdk/v6/go/aws/lb"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type computeConfig struct {
	Environment  string
	GatewayMode  string
	DesiredCount int
	ImageTag     string
}

type computeOutputs struct {
	EcrRepoURL  pulumi.StringOutput
	AlbDNSName  pulumi.StringOutput
	ClusterName pulumi.StringOutput
	ServiceName pulumi.StringOutput
}

func createCompute(
	ctx *pulumi.Context,
	namePrefix string,
	cfg computeConfig,
	net *networkOutputs,
	sec *secretsOutputs,
	tags pulumi.StringMap,
) (*computeOutputs, error) {
	regionRes, err := aws.GetRegion(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("resolve aws region: %w", err)
	}

	repo, err := ecr.NewRepository(ctx, namePrefix+"-ecr", &ecr.RepositoryArgs{
		Name:                 pulumi.String(namePrefix),
		ImageTagMutability:   pulumi.String("MUTABLE"),
		ImageScanningConfiguration: &ecr.RepositoryImageScanningConfigurationArgs{
			ScanOnPush: pulumi.Bool(true),
		},
		Tags: mergeTags(tags, "Name", namePrefix+"-ecr"),
	})
	if err != nil {
		return nil, err
	}

	lifecyclePolicy, _ := json.Marshal(map[string]any{
		"rules": []map[string]any{
			{
				"rulePriority": 1,
				"description":  "Keep last 10 images",
				"selection": map[string]any{
					"tagStatus":   "any",
					"countType":   "imageCountMoreThan",
					"countNumber": 10,
				},
				"action": map[string]string{"type": "expire"},
			},
		},
	})
	if _, err := ecr.NewLifecyclePolicy(ctx, namePrefix+"-ecr-lifecycle", &ecr.LifecyclePolicyArgs{
		Repository: repo.Name,
		Policy:     pulumi.String(string(lifecyclePolicy)),
	}); err != nil {
		return nil, err
	}

	logGroup, err := cloudwatch.NewLogGroup(ctx, namePrefix+"-logs", &cloudwatch.LogGroupArgs{
		Name:            pulumi.String("/ecs/" + namePrefix),
		RetentionInDays: pulumi.Int(14),
		Tags:            mergeTags(tags, "Name", namePrefix+"-logs"),
	})
	if err != nil {
		return nil, err
	}

	assumeRolePolicy, _ := json.Marshal(map[string]any{
		"Version": "2012-10-17",
		"Statement": []map[string]any{
			{
				"Effect":    "Allow",
				"Principal": map[string]string{"Service": "ecs-tasks.amazonaws.com"},
				"Action":    "sts:AssumeRole",
			},
		},
	})

	execRole, err := iam.NewRole(ctx, namePrefix+"-ecs-exec-role", &iam.RoleArgs{
		AssumeRolePolicy: pulumi.String(string(assumeRolePolicy)),
		Tags:             mergeTags(tags, "Name", namePrefix+"-ecs-exec-role"),
	})
	if err != nil {
		return nil, err
	}

	if _, err := iam.NewRolePolicyAttachment(ctx, namePrefix+"-ecs-exec-policy", &iam.RolePolicyAttachmentArgs{
		Role:      execRole.Name,
		PolicyArn: pulumi.String("arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"),
	}); err != nil {
		return nil, err
	}

	// Least-privilege policy allowing ECS to inject only this service's secrets.
	secretsAccessPolicy := pulumi.All(sec.DatabaseURLSecretArn, sec.GatewaysSecretArn).ApplyT(func(args []any) (string, error) {
		doc := map[string]any{
			"Version": "2012-10-17",
			"Statement": []map[string]any{
				{
					"Effect": "Allow",
					"Action": []string{"secretsmanager:GetSecretValue"},
					"Resource": []string{
						args[0].(string),
						args[1].(string),
					},
				},
			},
		}
		raw, err := json.Marshal(doc)
		return string(raw), err
	}).(pulumi.StringOutput)

	if _, err := iam.NewRolePolicy(ctx, namePrefix+"-ecs-secrets-policy", &iam.RolePolicyArgs{
		Role:   execRole.ID(),
		Policy: secretsAccessPolicy,
	}); err != nil {
		return nil, err
	}

	taskRole, err := iam.NewRole(ctx, namePrefix+"-ecs-task-role", &iam.RoleArgs{
		AssumeRolePolicy: pulumi.String(string(assumeRolePolicy)),
		Tags:             mergeTags(tags, "Name", namePrefix+"-ecs-task-role"),
	})
	if err != nil {
		return nil, err
	}

	alb, err := lb.NewLoadBalancer(ctx, namePrefix+"-alb", &lb.LoadBalancerArgs{
		Internal:         pulumi.Bool(false),
		LoadBalancerType: pulumi.String("application"),
		SecurityGroups:   pulumi.StringArray{net.AlbSGID},
		Subnets:          net.PublicSubnetIDs,
		Tags:             mergeTags(tags, "Name", namePrefix+"-alb"),
	})
	if err != nil {
		return nil, err
	}

	targetGroup, err := lb.NewTargetGroup(ctx, namePrefix+"-tg", &lb.TargetGroupArgs{
		Port:       pulumi.Int(8080),
		Protocol:   pulumi.String("HTTP"),
		TargetType: pulumi.String("ip"),
		VpcId:      net.VpcID,
		HealthCheck: &lb.TargetGroupHealthCheckArgs{
			Path:                pulumi.String("/health"),
			Protocol:            pulumi.String("HTTP"),
			Matcher:             pulumi.String("200"),
			Interval:            pulumi.Int(30),
			Timeout:             pulumi.Int(5),
			HealthyThreshold:    pulumi.Int(2),
			UnhealthyThreshold:  pulumi.Int(3),
		},
		Tags: mergeTags(tags, "Name", namePrefix+"-tg"),
	})
	if err != nil {
		return nil, err
	}

	// Note: In production with a custom domain, attach an ACM certificate on port 443
	// and redirect port 80 -> 443.
	listener, err := lb.NewListener(ctx, namePrefix+"-http-listener", &lb.ListenerArgs{
		LoadBalancerArn: alb.Arn,
		Port:            pulumi.Int(80),
		Protocol:        pulumi.String("HTTP"),
		DefaultActions: lb.ListenerDefaultActionArray{
			&lb.ListenerDefaultActionArgs{
				Type:           pulumi.String("forward"),
				TargetGroupArn: targetGroup.Arn,
			},
		},
	})
	if err != nil {
		return nil, err
	}

	cluster, err := ecs.NewCluster(ctx, namePrefix+"-cluster", &ecs.ClusterArgs{
		Name: pulumi.String(namePrefix + "-cluster"),
		Settings: ecs.ClusterSettingArray{
			&ecs.ClusterSettingArgs{
				Name:  pulumi.String("containerInsights"),
				Value: pulumi.String("enabled"),
			},
		},
		Tags: mergeTags(tags, "Name", namePrefix+"-cluster"),
	})
	if err != nil {
		return nil, err
	}

	containerDefs := pulumi.All(
		repo.RepositoryUrl,
		logGroup.Name,
		sec.DatabaseURLSecretArn,
		sec.GatewaysSecretArn,
	).ApplyT(func(args []any) (string, error) {
		imageURI := fmt.Sprintf("%s:%s", args[0].(string), cfg.ImageTag)
		logGroupName := args[1].(string)
		dbSecretArn := args[2].(string)
		gwSecretArn := args[3].(string)

		defs := []map[string]any{
			{
				"name":      "api",
				"image":     imageURI,
				"essential": true,
				"portMappings": []map[string]any{
					{
						"containerPort": 8080,
						"hostPort":      8080,
						"protocol":      "tcp",
					},
				},
				"environment": []map[string]string{
					{"name": "APP_ENV", "value": cfg.Environment},
					{"name": "APP_PORT", "value": "8080"},
					{"name": "LOG_LEVEL", "value": "info"},
					{"name": "GATEWAY_MODE", "value": cfg.GatewayMode},
					{"name": "OPENPAY_BASE_URL", "value": "https://sandbox-api.openpay.mx/v1"},
					{"name": "WOMPI_BASE_URL", "value": "https://sandbox.wompi.co/v1"},
				},
				"secrets": []map[string]string{
					{"name": "DATABASE_URL", "valueFrom": dbSecretArn},
					{"name": "OPENPAY_MERCHANT_ID", "valueFrom": gwSecretArn + ":OPENPAY_MERCHANT_ID::"},
					{"name": "OPENPAY_PRIVATE_KEY", "valueFrom": gwSecretArn + ":OPENPAY_PRIVATE_KEY::"},
					{"name": "OPENPAY_WEBHOOK_SECRET", "valueFrom": gwSecretArn + ":OPENPAY_WEBHOOK_SECRET::"},
					{"name": "WOMPI_PUBLIC_KEY", "valueFrom": gwSecretArn + ":WOMPI_PUBLIC_KEY::"},
					{"name": "WOMPI_PRIVATE_KEY", "valueFrom": gwSecretArn + ":WOMPI_PRIVATE_KEY::"},
					{"name": "WOMPI_EVENTS_SECRET", "valueFrom": gwSecretArn + ":WOMPI_EVENTS_SECRET::"},
				},
				"logConfiguration": map[string]any{
					"logDriver": "awslogs",
					"options": map[string]string{
						"awslogs-group":         logGroupName,
						"awslogs-region":        regionRes.Name,
						"awslogs-stream-prefix": "api",
					},
				},
			},
		}
		raw, err := json.Marshal(defs)
		return string(raw), err
	}).(pulumi.StringOutput)

	taskDef, err := ecs.NewTaskDefinition(ctx, namePrefix+"-task", &ecs.TaskDefinitionArgs{
		Family:                  pulumi.String(namePrefix + "-api"),
		NetworkMode:             pulumi.String("awsvpc"),
		RequiresCompatibilities: pulumi.StringArray{pulumi.String("FARGATE")},
		Cpu:                     pulumi.String("256"),
		Memory:                  pulumi.String("512"),
		ExecutionRoleArn:        execRole.Arn,
		TaskRoleArn:             taskRole.Arn,
		ContainerDefinitions:    containerDefs,
		Tags:                    mergeTags(tags, "Name", namePrefix+"-task"),
	})
	if err != nil {
		return nil, err
	}

	service, err := ecs.NewService(ctx, namePrefix+"-service", &ecs.ServiceArgs{
		Name:            pulumi.String(namePrefix + "-api"),
		Cluster:         cluster.Arn,
		TaskDefinition:  taskDef.Arn,
		DesiredCount:    pulumi.Int(cfg.DesiredCount),
		LaunchType:      pulumi.String("FARGATE"),
		HealthCheckGracePeriodSeconds: pulumi.Int(60),
		DeploymentCircuitBreaker: &ecs.ServiceDeploymentCircuitBreakerArgs{
			Enable:   pulumi.Bool(true),
			Rollback: pulumi.Bool(true),
		},
		NetworkConfiguration: &ecs.ServiceNetworkConfigurationArgs{
			AssignPublicIp: pulumi.Bool(false),
			Subnets:        net.PrivateSubnetIDs,
			SecurityGroups: pulumi.StringArray{net.EcsSGID},
		},
		LoadBalancers: ecs.ServiceLoadBalancerArray{
			&ecs.ServiceLoadBalancerArgs{
				TargetGroupArn: targetGroup.Arn,
				ContainerName:  pulumi.String("api"),
				ContainerPort:  pulumi.Int(8080),
			},
		},
		Tags: mergeTags(tags, "Name", namePrefix+"-service"),
	}, pulumi.DependsOn([]pulumi.Resource{listener}))
	if err != nil {
		return nil, err
	}

	return &computeOutputs{
		EcrRepoURL:  repo.RepositoryUrl,
		AlbDNSName:  alb.DnsName,
		ClusterName: cluster.Name,
		ServiceName: service.Name,
	}, nil
}
