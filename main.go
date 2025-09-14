package main

import (
	"fmt"
	"strings"

	"github.com/pulumi/pulumi-aws/sdk/v5/go/aws/cloudwatch"
	"github.com/pulumi/pulumi-aws/sdk/v5/go/aws/ec2"
	"github.com/pulumi/pulumi-aws/sdk/v5/go/aws/ecs"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func main() {
	pulumi.Run(func(ctx *pulumi.Context) error {
		region, exists := ctx.GetConfig("aws:region")
		if !exists {
			println("aws region not set in pulumi config")
			return nil
		}

		cores, exists := ctx.GetConfig("aws-go-example:cpu")
		if !exists {
			cores = "256"
		}
		ram, exists := ctx.GetConfig("aws-go-example:memory")
		if !exists {
			ram = "512"
		}

		docker_image, exists := ctx.GetConfig("aws-go-example:dockerImage")
		if !exists {
			println("docker image not set in pulumi config")
			return nil
		}
		lab_role_arn, exists := ctx.GetConfig("aws-go-example:labRoleArn")
		if !exists {
			println("iam role not set in pulumi config")
			return nil
		}
		vpc_id, exists := ctx.GetConfig("aws-go-example:vpcId")
		if !exists {
			println("vpc id not set in pulumi config")
			return nil
		}

		subnet_ids, exists := ctx.GetConfig("aws-go-example:subnets")
		if !exists {
			println("subnets not set in pulumi config")
			return nil
		}

		cluster, err := ecs.NewCluster(ctx, "anime-cluster", &ecs.ClusterArgs{
			Name: pulumi.String("AnimeCluster"),
		})
		if err != nil {
			println("error creating cluster")
			return err
		}

		log_group, err := cloudwatch.NewLogGroup(ctx, "anime-log-group", &cloudwatch.LogGroupArgs{
			Name:            pulumi.String("/ecs/anime-api"),
			RetentionInDays: pulumi.Int(1),
		})
		if err != nil {
			println("error creating log group")
			return err
		}

		security_group, err := ec2.NewSecurityGroup(ctx, "anime-sg", &ec2.SecurityGroupArgs{
			VpcId: pulumi.String(vpc_id),
			Ingress: ec2.SecurityGroupIngressArray{
				&ec2.SecurityGroupIngressArgs{
					Protocol:   pulumi.String("tcp"),
					FromPort:   pulumi.Int(3000),
					ToPort:     pulumi.Int(3000),
					CidrBlocks: pulumi.StringArray{pulumi.String("0.0.0.0/0")},
				},
			},
		})
		if err != nil {
			println("error creating security group")
			return err
		}

		container_definitions := pulumi.All(log_group.Name).ApplyT(func(args []any) (string, error) {
			log_group_name := args[0].(string)

			def := fmt.Sprintf(`[{
				"name": "crud-api",
				"image": "%s",
				"portMappings": [{
					"containerPort": 3000,
					"protocol": "tcp"
				}],
				"logConfiguration": {
					"logDriver": "awslogs",
					"options": {
						"awslogs-group": "%s",
						"awslogs-region": "%s",
						"awslogs-stream-prefix": "crudapi"
					}
				},
				"environment": [{
					"name": "HOST",
					"value": "0.0.0.0"
				}]
			}]`, docker_image, log_group_name, region)

			return def, nil
		}).(pulumi.StringOutput)

		task_definition, err := ecs.NewTaskDefinition(ctx, "anime-task-def", &ecs.TaskDefinitionArgs{
			Family:                  pulumi.String("anime-api-task"),
			Cpu:                     pulumi.String(cores),
			Memory:                  pulumi.String(ram),
			NetworkMode:             pulumi.String("awsvpc"),
			RequiresCompatibilities: pulumi.StringArray{pulumi.String("FARGATE")},
			ExecutionRoleArn:        pulumi.String(lab_role_arn),
			TaskRoleArn:             pulumi.String(lab_role_arn),
			ContainerDefinitions:    container_definitions,
		})
		if err != nil {
			println("error creating task definition")
			return err
		}

		service, err := ecs.NewService(ctx, "anime-api-service", &ecs.ServiceArgs{
			Cluster:        cluster.Arn,
			LaunchType:     pulumi.String("FARGATE"),
			DesiredCount:   pulumi.Int(1),
			TaskDefinition: task_definition.Arn,
			NetworkConfiguration: &ecs.ServiceNetworkConfigurationArgs{
				AssignPublicIp: pulumi.Bool(true),
				Subnets:        pulumi.ToStringArray(strings.Split(subnet_ids, " ")),
				SecurityGroups: pulumi.StringArray{security_group.ID()},
			},
		})
		if err != nil {
			println("error creating ecs service")
			return err
		}

		ctx.Export("serviceName", service.Name)
		ctx.Export("clusterName", cluster.Name)
		return nil
	})
}
