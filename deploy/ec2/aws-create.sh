#!/bin/bash
# Makes the AWS pieces for the sleep planner: firewall, key pair, backup bucket, role, one machine,
# fixed address. You run it once, in AWS CloudShell (SETUP.md step 2). It shows the monthly cost and
# makes nothing until you type yes. It never changes a piece it did not make.
#
#   SSH_FROM=203.0.113.7 SSH_PUBLIC_KEY=~/sleep-planner.pub BUCKET=sleep-planner-backup-x7k2 ./aws-create.sh
#
# SSH_FROM        1 to 5 public IPv4 addresses that may log in (port 22), commas between.
# SSH_PUBLIC_KEY  file with your public key, one line: ssh-ed25519 or ssh-rsa.
# BUCKET          name of the new backup bucket; no one else in the world may have it.
# REGION          ca-central-1 (default) or us-east-1.
# SIZE            t4g.small (default) or t4g.medium.
# NAME            name and tag of every piece, sleep-planner by default.
set -u -o pipefail

SSH_FROM="${SSH_FROM:-}"
SSH_PUBLIC_KEY="${SSH_PUBLIC_KEY:-}"
BUCKET="${BUCKET:-}"
REGION="${REGION:-ca-central-1}"
SIZE="${SIZE:-t4g.small}"
NAME="${NAME:-sleep-planner}"
export AWS_PAGER=""

usage() {
	echo "aws-create: $1" >&2
	exit 2
}

# public_ipv4 <address>: four plain numbers, and not a private or reserved range.
public_ipv4() {
	[[ "$1" =~ ^(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]{0,2})$ ]] || return 1
	local a="${BASH_REMATCH[1]}" b="${BASH_REMATCH[2]}" c="${BASH_REMATCH[3]}" d="${BASH_REMATCH[4]}"
	[ "$a" -le 255 ] && [ "$b" -le 255 ] && [ "$c" -le 255 ] && [ "$d" -le 255 ] || return 1
	case "$a" in 0 | 10 | 127) return 1 ;; esac
	[ "$a" -ge 224 ] && return 1
	[ "$a" -eq 100 ] && [ "$b" -ge 64 ] && [ "$b" -le 127 ] && return 1
	[ "$a" -eq 169 ] && [ "$b" -eq 254 ] && return 1
	[ "$a" -eq 172 ] && [ "$b" -ge 16 ] && [ "$b" -le 31 ] && return 1
	[ "$a" -eq 192 ] && [ "$b" -eq 168 ] && return 1
	return 0
}

# 1. The inputs, before any AWS call.
[ -n "$SSH_FROM" ] || usage "set SSH_FROM to the address you log in from (curl -s https://checkip.amazonaws.com on your Mac)"
case "$SSH_FROM" in *[!0-9.,]* | ,* | *, | *,,*) usage "SSH_FROM: only plain IPv4 addresses, commas between, no /" ;; esac
ssh_ranges=""
seen=","
count=0
IFS=',' read -r -a addresses <<<"$SSH_FROM"
for ip in "${addresses[@]}"; do
	public_ipv4 "$ip" || usage "SSH_FROM: $ip is not one public IPv4 address"
	case "$seen" in *",$ip,"*) usage "SSH_FROM: $ip is there twice" ;; esac
	seen="$seen$ip,"
	count=$((count + 1))
	ssh_ranges="$ssh_ranges${ssh_ranges:+,}{\"CidrIp\":\"$ip/32\"}"
done
[ "$count" -le 5 ] || usage "SSH_FROM: at most 5 addresses"

[ -f "$SSH_PUBLIC_KEY" ] || usage "SSH_PUBLIC_KEY: no such file: ${SSH_PUBLIC_KEY:-(not set)}"
key=$(cat "$SSH_PUBLIC_KEY")
key_line='^(ssh-ed25519|ssh-rsa) [A-Za-z0-9+/=]+( [^[:cntrl:]]*)?$'
[[ "$key" =~ $key_line ]] ||
	usage "SSH_PUBLIC_KEY: $SSH_PUBLIC_KEY is not one public key line (use the .pub file, never the private one)"

[[ "$BUCKET" =~ ^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$ ]] || usage "BUCKET: 3 to 63 small letters, digits and dashes"
[[ "$NAME" =~ ^[a-z0-9][a-z0-9-]{0,40}$ ]] || usage "NAME: small letters, digits and dashes"

# Prices from AWS's price files, 2026-12-26: machine 730 h, address $0.005 an hour, 30 GB gp3.
free=""
case "$REGION $SIZE" in
"ca-central-1 t4g.small") price=19.70 free=6.30 ;;
"us-east-1 t4g.small") price=18.30 free=6.05 ;;
"ca-central-1 t4g.medium") price=33.20 ;;
"us-east-1 t4g.medium") price=30.60 ;;
*) usage "REGION must be ca-central-1 or us-east-1, SIZE t4g.small or t4g.medium" ;;
esac

# 2. Look before making anything.
stop() {
	echo "aws-create: $1" >&2
	echo "Nothing was made." >&2
	exit 1
}

# found <label> <aws words...>: stops if the read prints an id, or if it fails.
found() {
	local label="$1" out
	shift
	out=$(aws "$@" --region "$REGION" --output text) || stop "could not look for the $label (error above)"
	case "$out" in "" | None) ;; *) stop "a $label named $NAME is already there ($out). Pick another NAME." ;; esac
}

# absent <label> <not-found text> <aws words...>: stops unless AWS says there is none.
absent() {
	local label="$1" gone="$2" err
	shift 2
	if err=$(aws "$@" 2>&1 >/dev/null); then stop "$label is already there. Pick another name."; fi
	case "$err" in *"($gone)"*) ;; *) stop "$label is taken, or could not be checked: $err" ;; esac
}

vpc=$(aws ec2 describe-vpcs --filters Name=is-default,Values=true --query 'Vpcs[0].VpcId' --region "$REGION" --output text) ||
	stop "could not read the account's networks (error above)"
case "$vpc" in "" | None) stop "this account has no default VPC in $REGION. Make one: aws ec2 create-default-vpc --region $REGION" ;; esac

found "security group" ec2 describe-security-groups --filters "Name=group-name,Values=$NAME" --query 'SecurityGroups[].GroupId'
found "key pair" ec2 describe-key-pairs --filters "Name=key-name,Values=$NAME" --query 'KeyPairs[].KeyPairId'
found "machine" ec2 describe-instances --filters "Name=tag:Name,Values=$NAME" \
	"Name=instance-state-name,Values=pending,running,stopping,stopped" --query 'Reservations[].Instances[].InstanceId'
found "fixed address" ec2 describe-addresses --filters "Name=tag:Name,Values=$NAME" --query 'Addresses[].AllocationId'
absent "the role $NAME" NoSuchEntity iam get-role --role-name "$NAME"
absent "the instance profile $NAME" NoSuchEntity iam get-instance-profile --instance-profile-name "$NAME"
absent "the bucket $BUCKET" 404 s3api head-bucket --bucket "$BUCKET" --region "$REGION"

ami=$(aws ssm get-parameter --name /aws/service/canonical/ubuntu/server/26.04/stable/current/arm64/hvm/ebs-gp3/ami-id \
	--query Parameter.Value --region "$REGION" --output text) || stop "could not find Ubuntu 26.04 (error above)"
# The disk settings must name the image's own first disk, or they would add a second one.
root=$(aws ec2 describe-images --image-ids "$ami" --query 'Images[0].RootDeviceName' --region "$REGION" --output text) ||
	stop "could not read the image $ami (error above)"
case "$root" in /dev/*) ;; *) stop "the image $ami has no first disk name ($root)" ;; esac

# 3. The cost, then your yes.
cat <<TEXT
This will make, in $REGION, each named $NAME:
  - one $SIZE machine with Ubuntu 26.04 and a 30 GB encrypted disk
  - one fixed address
  - a firewall: 80 and 443 open to everyone, 22 (SSH) only to $SSH_FROM
  - a private backup bucket, $BUCKET, and a role that may only add files to it

Cost: about \$$price a month, plus a few cents for the bucket (AWS prices, 2026-12-26, before tax).
TEXT
[ -z "$free" ] || cat <<TEXT
Until 2027-12-31 AWS gives each account 750 free hours a month of t4g.small, shared by all of its
machines. Only if no other t4g.small runs in this account: about \$$free a month.
TEXT
printf 'Type yes to make it: '
answer=""
read -r answer || true
[ "$answer" = yes ] || stop "you did not type yes."

# 4. Make the pieces. undo holds the commands that remove what was made, newest first.
undo=""
made() { undo="  $1"$'\n'"$undo"; }

fail() {
	echo >&2
	echo "aws-create: could not $1 (error above). Stopped." >&2
	if [ -n "$undo" ]; then
		echo "To remove what was made, so nothing bills, run these in this order:" >&2
		printf '%s' "$undo" >&2
	else
		echo "Nothing was made." >&2
	fi
	exit 1
}

tags() { printf 'ResourceType=%s,Tags=[{Key=Name,Value=%s}]' "$1" "$NAME"; }

echo "firewall..."
sg=$(aws ec2 create-security-group --group-name "$NAME" --description "Sleep planner: web, and SSH from home" \
	--vpc-id "$vpc" --tag-specifications "$(tags security-group)" --query GroupId --region "$REGION" --output text) ||
	fail "make the firewall"
made "aws ec2 delete-security-group --group-id $sg --region $REGION"
aws ec2 authorize-security-group-ingress --group-id "$sg" --region "$REGION" --ip-permissions "[
{\"IpProtocol\":\"tcp\",\"FromPort\":80,\"ToPort\":80,\"IpRanges\":[{\"CidrIp\":\"0.0.0.0/0\"}]},
{\"IpProtocol\":\"tcp\",\"FromPort\":443,\"ToPort\":443,\"IpRanges\":[{\"CidrIp\":\"0.0.0.0/0\"}]},
{\"IpProtocol\":\"tcp\",\"FromPort\":22,\"ToPort\":22,\"IpRanges\":[$ssh_ranges]}]" >/dev/null ||
	fail "set the firewall rules"

echo "key pair..."
aws ec2 import-key-pair --key-name "$NAME" --public-key-material "fileb://$SSH_PUBLIC_KEY" \
	--tag-specifications "$(tags key-pair)" --region "$REGION" >/dev/null || fail "add the key pair"
made "aws ec2 delete-key-pair --key-name $NAME --region $REGION"

echo "backup bucket..."
if [ "$REGION" = us-east-1 ]; then
	# us-east-1 is S3's default and may not be named.
	aws s3api create-bucket --bucket "$BUCKET" --region "$REGION" >/dev/null || fail "make the bucket"
else
	aws s3api create-bucket --bucket "$BUCKET" --region "$REGION" \
		--create-bucket-configuration "LocationConstraint=$REGION" >/dev/null || fail "make the bucket"
fi
made "aws s3api delete-bucket --bucket $BUCKET --region $REGION"
aws s3api put-bucket-tagging --bucket "$BUCKET" --region "$REGION" --tagging "TagSet=[{Key=Name,Value=$NAME}]" ||
	fail "tag the bucket"
aws s3api put-public-access-block --bucket "$BUCKET" --region "$REGION" --public-access-block-configuration \
	BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true || fail "close the bucket to the public"
aws s3api put-bucket-encryption --bucket "$BUCKET" --region "$REGION" --server-side-encryption-configuration \
	'{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"AES256"}}]}' || fail "encrypt the bucket"
aws s3api put-bucket-policy --bucket "$BUCKET" --region "$REGION" --policy \
	"{\"Version\":\"2012-10-17\",\"Statement\":[{\"Sid\":\"TLSOnly\",\"Effect\":\"Deny\",\"Principal\":\"*\",\"Action\":\"s3:*\",\"Resource\":[\"arn:aws:s3:::$BUCKET\",\"arn:aws:s3:::$BUCKET/*\"],\"Condition\":{\"Bool\":{\"aws:SecureTransport\":\"false\"}}}]}" ||
	fail "refuse plain http to the bucket"
aws s3api put-bucket-lifecycle-configuration --bucket "$BUCKET" --region "$REGION" --lifecycle-configuration \
	'{"Rules":[{"ID":"expire-backups","Status":"Enabled","Filter":{"Prefix":"db/"},"Expiration":{"Days":30},"AbortIncompleteMultipartUpload":{"DaysAfterInitiation":7}}]}' >/dev/null ||
	fail "set the 30 day limit"

echo "role..."
aws iam create-role --role-name "$NAME" --description "Sleep planner machine: may only add backups" \
	--tags "Key=Name,Value=$NAME" --assume-role-policy-document \
	'{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"ec2.amazonaws.com"},"Action":"sts:AssumeRole"}]}' >/dev/null ||
	fail "make the role"
made "aws iam delete-role --role-name $NAME"
# PutObject alone may also overwrite. With this condition S3 wants the if-none-match header, and
# then refuses a name that exists: a break-in on the machine cannot blank the old backups.
aws iam put-role-policy --role-name "$NAME" --policy-name add-backups --policy-document \
	"{\"Version\":\"2012-10-17\",\"Statement\":[{\"Effect\":\"Allow\",\"Action\":\"s3:PutObject\",\"Resource\":\"arn:aws:s3:::$BUCKET/db/*\",\"Condition\":{\"Null\":{\"s3:if-none-match\":\"false\"}}}]}" ||
	fail "limit the role"
made "aws iam delete-role-policy --role-name $NAME --policy-name add-backups"
aws iam create-instance-profile --instance-profile-name "$NAME" --tags "Key=Name,Value=$NAME" >/dev/null || fail "make the instance profile"
made "aws iam delete-instance-profile --instance-profile-name $NAME"
aws iam add-role-to-instance-profile --instance-profile-name "$NAME" --role-name "$NAME" || fail "fill the instance profile"
made "aws iam remove-role-from-instance-profile --instance-profile-name $NAME --role-name $NAME"

echo "machine..."
# Hop limit 1: the machine itself can use the role, its containers cannot. Standard credits: the
# default, unlimited, can bill extra. One token for every try: AWS then never starts two machines.
token="$NAME-$(date +%s)-$$"
try=1
while :; do
	if out=$(aws ec2 run-instances --image-id "$ami" --instance-type "$SIZE" --count 1 \
		--key-name "$NAME" --security-group-ids "$sg" --iam-instance-profile "Name=$NAME" \
		--block-device-mappings "[{\"DeviceName\":\"$root\",\"Ebs\":{\"Encrypted\":true,\"VolumeType\":\"gp3\",\"VolumeSize\":30,\"DeleteOnTermination\":true}}]" \
		--metadata-options HttpEndpoint=enabled,HttpTokens=required,HttpPutResponseHopLimit=1 \
		--credit-specification CpuCredits=standard --disable-api-termination --client-token "$token" \
		--tag-specifications "$(tags instance)" "$(tags volume)" \
		--query 'Instances[0].InstanceId' --region "$REGION" --output text 2>&1); then
		id=$(printf '%s\n' "$out" | tail -n 1)
		break
	fi
	# A new instance profile takes a few seconds to be known everywhere.
	case "$out" in
	*iamInstanceProfile*) [ "$try" -lt 6 ] || { echo "$out" >&2; fail "start the machine"; } ;;
	*) echo "$out" >&2; fail "start the machine" ;;
	esac
	try=$((try + 1))
	sleep 10
done
# Read from the bottom up: protection off, end it, wait until it is gone.
made "aws ec2 wait instance-terminated --instance-ids $id --region $REGION"
made "aws ec2 terminate-instances --instance-ids $id --region $REGION"
made "aws ec2 modify-instance-attribute --instance-id $id --no-disable-api-termination --region $REGION"
aws ec2 wait instance-running --instance-ids "$id" --region "$REGION" || fail "see the machine start"

echo "fixed address..."
address=$(aws ec2 allocate-address --domain vpc --tag-specifications "$(tags elastic-ip)" \
	--query '[AllocationId,PublicIp]' --region "$REGION" --output text) || fail "get a fixed address"
read -r eip ip <<<"$address"
made "aws ec2 release-address --allocation-id $eip --region $REGION"
aws ec2 associate-address --allocation-id "$eip" --instance-id "$id" --region "$REGION" >/dev/null || fail "give the machine its address"

cat <<TEXT

Done. Write these down:
  machine         $id
  address         $ip   (address id $eip)
  firewall        $sg
  backup bucket   $BUCKET   (region $REGION)

Next: point your DuckDNS name at $ip, then, on your Mac:
  ssh -i <your private key file> ubuntu@$ip
To remove everything later: SETUP.md, "Turn it all off".
TEXT
