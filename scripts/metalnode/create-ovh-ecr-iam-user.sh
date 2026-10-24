#!/usr/bin/env bash
# Create IAM user for OVH nknode → ECR (pull and/or push).
#
# Stage (default):
#   ./create-ovh-ecr-iam-user.sh
# Prod (account 222222222222, push to naoki-prod/environments):
#   NAOKI_OVH_ECR_IAM_USER=naoki-ovh-ecr-push \
#   NAOKI_ECR_REPO=naoki-prod/environments \
#   NAOKI_ECR_ACCESS=push \
#   ./create-ovh-ecr-iam-user.sh
set -euo pipefail

USER_NAME="${NAOKI_OVH_ECR_IAM_USER:-naoki-ovh-ecr-pull}"
REGION="${AWS_DEFAULT_REGION:-us-east-1}"
ACCOUNT_ID="$(aws sts get-caller-identity --query Account --output text)"
REPO_NAME="${NAOKI_ECR_REPO:-naoki-stage/environments}"
ACCESS="${NAOKI_ECR_ACCESS:-pull}" # pull | push
REPO_ARN="arn:aws:ecr:${REGION}:${ACCOUNT_ID}:repository/${REPO_NAME}"
POLICY_NAME="${USER_NAME}-ecr-${ACCESS}"
POLICY_DOC="$(mktemp)"
trap 'rm -f "$POLICY_DOC"' EXIT

PULL_ACTIONS='
        "ecr:BatchGetImage",
        "ecr:GetDownloadUrlForLayer",
        "ecr:BatchCheckLayerAvailability"'
PUSH_ACTIONS='
        "ecr:PutImage",
        "ecr:InitiateLayerUpload",
        "ecr:UploadLayerPart",
        "ecr:CompleteLayerUpload",
        "ecr:DescribeRepositories"'

ACTIONS="$PULL_ACTIONS"
if [[ "$ACCESS" == "push" ]]; then
  ACTIONS="${PULL_ACTIONS},${PUSH_ACTIONS}"
fi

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
${ACTIONS}
      ],
      "Resource": "$REPO_ARN"
    },
    {
      "Sid": "PullThroughCacheEcrPublic",
      "Effect": "Allow",
      "Action": [
        "ecr:BatchGetImage",
        "ecr:GetDownloadUrlForLayer",
        "ecr:BatchCheckLayerAvailability",
        "ecr:BatchImportUpstreamImage",
        "ecr:CreateRepository"
      ],
      "Resource": "arn:aws:ecr:${REGION}:${ACCOUNT_ID}:repository/ecr-public/*"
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
  --query Policy.Arn --output text 2>/dev/null || true)"
if [[ -z "${POLICY_ARN:-}" || "$POLICY_ARN" == "None" ]]; then
  POLICY_ARN="$(aws iam list-policies --scope Local --query "Policies[?PolicyName=='$POLICY_NAME'].Arn | [0]" --output text)"
  aws iam create-policy-version \
    --policy-arn "$POLICY_ARN" \
    --policy-document "file://$POLICY_DOC" \
    --set-as-default >/dev/null || true
fi

aws iam attach-user-policy --user-name "$USER_NAME" --policy-arn "$POLICY_ARN"

KEY_JSON="$(aws iam create-access-key --user-name "$USER_NAME" --output json)"
ACCESS_KEY="$(echo "$KEY_JSON" | jq -r '.AccessKey.AccessKeyId')"
SECRET_KEY="$(echo "$KEY_JSON" | jq -r '.AccessKey.SecretAccessKey')"

echo ""
echo "=== Merge into OVH /etc/naoki/ecr.env (do not commit) ==="
if [[ "$ACCESS" == "push" || "$REPO_NAME" == *prod* ]]; then
  cat <<EOF
AWS_DEFAULT_REGION=$REGION
NAOKI_ECR_REGISTRY_PROD=${ACCOUNT_ID}.dkr.ecr.${REGION}.amazonaws.com
AWS_ACCESS_KEY_ID_PROD=$ACCESS_KEY
AWS_SECRET_ACCESS_KEY_PROD=$SECRET_KEY
EOF
else
  cat <<EOF
AWS_DEFAULT_REGION=$REGION
NAOKI_ECR_REGISTRY=${ACCOUNT_ID}.dkr.ecr.${REGION}.amazonaws.com
AWS_ACCESS_KEY_ID=$ACCESS_KEY
AWS_SECRET_ACCESS_KEY=$SECRET_KEY
# optional aliases if you also keep prod keys on the same node:
# NAOKI_ECR_REGISTRY_STAGE=${ACCOUNT_ID}.dkr.ecr.${REGION}.amazonaws.com
# AWS_ACCESS_KEY_ID_STAGE=$ACCESS_KEY
# AWS_SECRET_ACCESS_KEY_STAGE=$SECRET_KEY
EOF
fi
echo ""
echo "Then: ./scripts/metalnode/install-ecr-login-ovh.sh  (or ecr-login-ovh.sh)"
