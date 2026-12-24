package main

import (
	"github.com/pulumi/pulumi-aws/sdk/v6/go/aws/rds"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type databaseOutputs struct {
	Endpoint    pulumi.StringOutput
	DatabaseURL pulumi.StringOutput
}

func createDatabase(
	ctx *pulumi.Context,
	namePrefix string,
	env string,
	net *networkOutputs,
	dbPassword pulumi.StringOutput,
	tags pulumi.StringMap,
) (*databaseOutputs, error) {
	subnetGroup, err := rds.NewSubnetGroup(ctx, namePrefix+"-db-subnets", &rds.SubnetGroupArgs{
		SubnetIds: net.PrivateSubnetIDs,
		Tags:      mergeTags(tags, "Name", namePrefix+"-db-subnets"),
	})
	if err != nil {
		return nil, err
	}

	const (
		dbName     = "payments_hub"
		dbUsername = "payments_admin"
	)

	isDev := env == "dev"

	db, err := rds.NewInstance(ctx, namePrefix+"-postgres", &rds.InstanceArgs{
		Identifier:            pulumi.String(namePrefix + "-postgres"),
		Engine:                pulumi.String("postgres"),
		EngineVersion:         pulumi.String("16.3"),
		InstanceClass:         pulumi.String("db.t4g.micro"),
		AllocatedStorage:      pulumi.Int(20),
		MaxAllocatedStorage:   pulumi.Int(50),
		StorageType:           pulumi.String("gp3"),
		StorageEncrypted:      pulumi.Bool(true),
		DbName:                pulumi.String(dbName),
		Username:              pulumi.String(dbUsername),
		Password:              dbPassword,
		DbSubnetGroupName:     subnetGroup.Name,
		VpcSecurityGroupIds:   pulumi.StringArray{net.RdsSGID},
		PubliclyAccessible:    pulumi.Bool(false),
		BackupRetentionPeriod: pulumi.Int(7),
		SkipFinalSnapshot:     pulumi.Bool(isDev),
		DeletionProtection:    pulumi.Bool(!isDev),
		Tags:                  mergeTags(tags, "Name", namePrefix+"-postgres"),
	})
	if err != nil {
		return nil, err
	}

	dbURL := pulumi.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=require",
		dbUsername,
		dbPassword,
		db.Address,
		db.Port,
		dbName,
	)

	return &databaseOutputs{
		Endpoint:    db.Endpoint,
		DatabaseURL: pulumi.ToSecret(dbURL).(pulumi.StringOutput),
	}, nil
}
