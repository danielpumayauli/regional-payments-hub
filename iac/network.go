package main

import (
	"fmt"

	"github.com/pulumi/pulumi-aws/sdk/v6/go/aws"
	"github.com/pulumi/pulumi-aws/sdk/v6/go/aws/ec2"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type networkOutputs struct {
	VpcID            pulumi.IDOutput
	PublicSubnetIDs  pulumi.StringArray
	PrivateSubnetIDs pulumi.StringArray
	AlbSGID          pulumi.IDOutput
	EcsSGID          pulumi.IDOutput
	RdsSGID          pulumi.IDOutput
}

func createNetwork(ctx *pulumi.Context, namePrefix string, tags pulumi.StringMap) (*networkOutputs, error) {
	azs, err := aws.GetAvailabilityZones(ctx, &aws.GetAvailabilityZonesArgs{
		State: pulumi.StringRef("available"),
	})
	if err != nil {
		return nil, fmt.Errorf("fetch availability zones: %w", err)
	}
	if len(azs.Names) < 2 {
		return nil, fmt.Errorf("expected at least 2 availability zones, got %d", len(azs.Names))
	}

	vpc, err := ec2.NewVpc(ctx, namePrefix+"-vpc", &ec2.VpcArgs{
		CidrBlock:          pulumi.String("10.20.0.0/16"),
		EnableDnsHostnames: pulumi.Bool(true),
		EnableDnsSupport:   pulumi.Bool(true),
		Tags:               mergeTags(tags, "Name", namePrefix+"-vpc"),
	})
	if err != nil {
		return nil, err
	}

	igw, err := ec2.NewInternetGateway(ctx, namePrefix+"-igw", &ec2.InternetGatewayArgs{
		VpcId: vpc.ID(),
		Tags:  mergeTags(tags, "Name", namePrefix+"-igw"),
	})
	if err != nil {
		return nil, err
	}

	publicRT, err := ec2.NewRouteTable(ctx, namePrefix+"-public-rt", &ec2.RouteTableArgs{
		VpcId: vpc.ID(),
		Routes: ec2.RouteTableRouteArray{
			&ec2.RouteTableRouteArgs{
				CidrBlock: pulumi.String("0.0.0.0/0"),
				GatewayId: igw.ID(),
			},
		},
		Tags: mergeTags(tags, "Name", namePrefix+"-public-rt"),
	})
	if err != nil {
		return nil, err
	}

	publicCidrs := []string{"10.20.1.0/24", "10.20.2.0/24"}
	privateCidrs := []string{"10.20.11.0/24", "10.20.12.0/24"}

	var publicSubnets []*ec2.Subnet
	var publicSubnetIDs pulumi.StringArray
	var privateSubnetIDs pulumi.StringArray

	for i := 0; i < 2; i++ {
		az := azs.Names[i]
		pubName := fmt.Sprintf("%s-public-%d", namePrefix, i+1)
		pubSubnet, err := ec2.NewSubnet(ctx, pubName, &ec2.SubnetArgs{
			VpcId:               vpc.ID(),
			CidrBlock:           pulumi.String(publicCidrs[i]),
			AvailabilityZone:    pulumi.String(az),
			MapPublicIpOnLaunch: pulumi.Bool(true),
			Tags:                mergeTags(tags, "Name", pubName),
		})
		if err != nil {
			return nil, err
		}

		if _, err := ec2.NewRouteTableAssociation(ctx, pubName+"-rta", &ec2.RouteTableAssociationArgs{
			SubnetId:     pubSubnet.ID(),
			RouteTableId: publicRT.ID(),
		}); err != nil {
			return nil, err
		}

		publicSubnets = append(publicSubnets, pubSubnet)
		publicSubnetIDs = append(publicSubnetIDs, pubSubnet.ID())
	}

	// Single NAT Gateway in AZ-1 keeps dev/portfolio costs predictable while
	// allowing ECS tasks in private subnets to reach ECR, Secrets Manager, and payment gateways.
	natEIP, err := ec2.NewEip(ctx, namePrefix+"-nat-eip", &ec2.EipArgs{
		Domain: pulumi.String("vpc"),
		Tags:   mergeTags(tags, "Name", namePrefix+"-nat-eip"),
	})
	if err != nil {
		return nil, err
	}

	natGW, err := ec2.NewNatGateway(ctx, namePrefix+"-nat", &ec2.NatGatewayArgs{
		AllocationId: natEIP.ID(),
		SubnetId:     publicSubnets[0].ID(),
		Tags:         mergeTags(tags, "Name", namePrefix+"-nat"),
	}, pulumi.DependsOn([]pulumi.Resource{igw}))
	if err != nil {
		return nil, err
	}

	privateRT, err := ec2.NewRouteTable(ctx, namePrefix+"-private-rt", &ec2.RouteTableArgs{
		VpcId: vpc.ID(),
		Routes: ec2.RouteTableRouteArray{
			&ec2.RouteTableRouteArgs{
				CidrBlock:    pulumi.String("0.0.0.0/0"),
				NatGatewayId: natGW.ID(),
			},
		},
		Tags: mergeTags(tags, "Name", namePrefix+"-private-rt"),
	})
	if err != nil {
		return nil, err
	}

	for i := 0; i < 2; i++ {
		az := azs.Names[i]
		privName := fmt.Sprintf("%s-private-%d", namePrefix, i+1)
		privSubnet, err := ec2.NewSubnet(ctx, privName, &ec2.SubnetArgs{
			VpcId:            vpc.ID(),
			CidrBlock:        pulumi.String(privateCidrs[i]),
			AvailabilityZone: pulumi.String(az),
			Tags:             mergeTags(tags, "Name", privName),
		})
		if err != nil {
			return nil, err
		}

		if _, err := ec2.NewRouteTableAssociation(ctx, privName+"-rta", &ec2.RouteTableAssociationArgs{
			SubnetId:     privSubnet.ID(),
			RouteTableId: privateRT.ID(),
		}); err != nil {
			return nil, err
		}

		privateSubnetIDs = append(privateSubnetIDs, privSubnet.ID())
	}

	// Chained least-privilege Security Groups: Internet -> ALB -> ECS -> RDS
	albSG, err := ec2.NewSecurityGroup(ctx, namePrefix+"-alb-sg", &ec2.SecurityGroupArgs{
		VpcId:       vpc.ID(),
		Description: pulumi.String("Allow inbound HTTP traffic to ALB"),
		Ingress: ec2.SecurityGroupIngressArray{
			&ec2.SecurityGroupIngressArgs{
				Protocol:   pulumi.String("tcp"),
				FromPort:   pulumi.Int(80),
				ToPort:     pulumi.Int(80),
				CidrBlocks: pulumi.StringArray{pulumi.String("0.0.0.0/0")},
			},
		},
		Egress: ec2.SecurityGroupEgressArray{
			&ec2.SecurityGroupEgressArgs{
				Protocol:   pulumi.String("-1"),
				FromPort:   pulumi.Int(0),
				ToPort:     pulumi.Int(0),
				CidrBlocks: pulumi.StringArray{pulumi.String("0.0.0.0/0")},
			},
		},
		Tags: mergeTags(tags, "Name", namePrefix+"-alb-sg"),
	})
	if err != nil {
		return nil, err
	}

	ecsSG, err := ec2.NewSecurityGroup(ctx, namePrefix+"-ecs-sg", &ec2.SecurityGroupArgs{
		VpcId:       vpc.ID(),
		Description: pulumi.String("Allow inbound API traffic only from ALB"),
		Ingress: ec2.SecurityGroupIngressArray{
			&ec2.SecurityGroupIngressArgs{
				Protocol:       pulumi.String("tcp"),
				FromPort:       pulumi.Int(8080),
				ToPort:         pulumi.Int(8080),
				SecurityGroups: pulumi.StringArray{albSG.ID()},
			},
		},
		Egress: ec2.SecurityGroupEgressArray{
			&ec2.SecurityGroupEgressArgs{
				Protocol:   pulumi.String("-1"),
				FromPort:   pulumi.Int(0),
				ToPort:     pulumi.Int(0),
				CidrBlocks: pulumi.StringArray{pulumi.String("0.0.0.0/0")},
			},
		},
		Tags: mergeTags(tags, "Name", namePrefix+"-ecs-sg"),
	})
	if err != nil {
		return nil, err
	}

	rdsSG, err := ec2.NewSecurityGroup(ctx, namePrefix+"-rds-sg", &ec2.SecurityGroupArgs{
		VpcId:       vpc.ID(),
		Description: pulumi.String("Allow PostgreSQL traffic only from ECS Fargate tasks"),
		Ingress: ec2.SecurityGroupIngressArray{
			&ec2.SecurityGroupIngressArgs{
				Protocol:       pulumi.String("tcp"),
				FromPort:       pulumi.Int(5432),
				ToPort:         pulumi.Int(5432),
				SecurityGroups: pulumi.StringArray{ecsSG.ID()},
			},
		},
		Tags: mergeTags(tags, "Name", namePrefix+"-rds-sg"),
	})
	if err != nil {
		return nil, err
	}

	return &networkOutputs{
		VpcID:            vpc.ID(),
		PublicSubnetIDs:  publicSubnetIDs,
		PrivateSubnetIDs: privateSubnetIDs,
		AlbSGID:          albSG.ID(),
		EcsSGID:          ecsSG.ID(),
		RdsSGID:          rdsSG.ID(),
	}, nil
}
