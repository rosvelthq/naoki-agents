#!/usr/bin/env bash
# Create IAM user naoki-ovh-ecr-pull (ECR read-only for naoki-stage/environments).
set -euo pipefail

USER_NAME="${NAOKI_OVH_ECR_IAM_USER:-naoki-ovh-ecr-pull}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
ACCOUNT_ID="$(aws sts get-caller-identity --query Account --output text)"
REPO_ARN="arn:aws:ecr:${REGION}:${ACCOUNT_ID}:repository/naoki-stage/environments"
POLICY_NAME="${USER_NAME}-ecr-read"
POLICY_DOC="$(mktemp)"
trap 'rm -f "$POLICY_DOC"' EXIT

cat >"$POLICY_DOC" <<EOF
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": "ecr:GetAuthorizationToken",
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "ecr:BatchGetImage",
        "ecr:GetDownloadUrlForLayer",
        "ecr:BatchCheckLayerAvailability"
      ],
      "Resource": "$REPO_ARN"
    }
  ]
}
EOF

if ! aws iam get-user --user-name "$USER_NAME" >/dev/null 2>&1; then
  aws iam create-user --user-name "$USER_NAME"
  echo "created user $USER_NAME"
else
  echo "user $USER_NAME exists"
fi

POLICY_ARN="$(aws iam create-policy \
  --policy-name "$POLICY_NAME" \
  --policy-document "file://$POLICY_DOC" \
  --query Policy.Arn --output text 2>/dev/null || \
  aws iam list-policies --scope Local --query "Policies[?PolicyName=='$POLICY_NAME'].Arn | [0]" --output text)"

aws iam attach-user-policy --user-name "$USER_NAME" --policy-arn "$POLICY_ARN"

KEY_JSON="$(aws iam create-access-key --user-name "$USER_NAME" --output json)"
ACCESS_KEY="$(echo "$KEY_JSON" | jq -r '.AccessKey.AccessKeyId')"
SECRET_KEY="$(echo "$KEY_JSON" | jq -r '.AccessKey.SecretAccessKey')"

echo ""
echo "=== Add to OVH /etc/naoki/ecr.env (do not commit) ==="
cat <<EOF
AWS_DEFAULT_REGION=$REGION
NAOKI_ECR_REGISTRY=${ACCOUNT_ID}.dkr.ecr.${REGION}.amazonaws.com
AWS_ACCESS_KEY_ID=$ACCESS_KEY
AWS_SECRET_ACCESS_KEY=$SECRET_KEY
EOF
echo ""
echo "Then: ./tools/microvm/scripts/install-ecr-login-ovh.sh"
