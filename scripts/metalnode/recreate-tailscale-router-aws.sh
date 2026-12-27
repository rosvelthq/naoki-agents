#!/usr/bin/env bash
# Requires the Terraform tree omitted from the archive; kept for reference.
# Recreate the stage Tailscale router EC2 (joins tailnet via TAILSCALE_AUTHKEY secret).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT/terraform"

eval "$(aws configure export-credentials --format env)"
aws sts get-caller-identity >/dev/null

IMAGE_TAG="${IMAGE_TAG:-$(aws ecs describe-task-definition --task-definition example-stage-naoki-api --region us-east-1 \
  --query 'taskDefinition.containerDefinitions[0].image' --output text | sed 's/.*://')}"

terraform init -backend-config=backends/stage.hcl -input=false
terraform state rm 'aws_route.tailscale[0]' 2>/dev/null || true
terraform taint 'aws_instance.tailscale_router[0]' 2>/dev/null || true
terraform apply -var-file=vars/stage.tfvars -var="image_tag=$IMAGE_TAG" -auto-approve

echo ""
echo "Wait ~2 min, then refresh https://login.tailscale.com/admin/machines"
echo "You should see: naoki-stage-ts-router"
echo "If 'Subnet routes' pending → Approve"
