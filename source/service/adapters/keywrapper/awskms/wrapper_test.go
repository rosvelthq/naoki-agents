package awskms

import (
	"bytes"
	"context"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/kms/types"
)

type fakeKMS struct {
	gotKeyID   string
	gotSpec    types.DataKeySpec
	decryptRef string
}

func (f *fakeKMS) GenerateDataKey(_ context.Context, in *kms.GenerateDataKeyInput, _ ...func(*kms.Options)) (*kms.GenerateDataKeyOutput, error) {
	f.gotKeyID, f.gotSpec = aws.ToString(in.KeyId), in.KeySpec
	return &kms.GenerateDataKeyOutput{
		Plaintext: []byte("plain-data-key-32-bytes-long!!!!"), CiphertextBlob: []byte("wrapped"),
		KeyId: aws.String("arn:aws:kms:us-east-1:1:key/abc"),
	}, nil
}

func (f *fakeKMS) Decrypt(_ context.Context, in *kms.DecryptInput, _ ...func(*kms.Options)) (*kms.DecryptOutput, error) {
	f.decryptRef = aws.ToString(in.KeyId)
	if !bytes.Equal(in.CiphertextBlob, []byte("wrapped")) {
		return nil, context.Canceled
	}
	return &kms.DecryptOutput{Plaintext: []byte("plain-data-key-32-bytes-long!!!!")}, nil
}

func TestNewDataKeyAsksForAES256AndStoresTheKeyARN(t *testing.T) {
	f := &fakeKMS{}
	w := NewWithAPI(f, "alias/example-stage-org-keys")
	plain, wrapped, ref, err := w.NewDataKey(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if f.gotKeyID != "alias/example-stage-org-keys" || f.gotSpec != types.DataKeySpecAes256 {
		t.Fatalf("request key=%q spec=%q", f.gotKeyID, f.gotSpec)
	}
	if len(plain) != 32 || string(wrapped) != "wrapped" || ref != "arn:aws:kms:us-east-1:1:key/abc" {
		t.Fatalf("plain=%d wrapped=%q ref=%q", len(plain), wrapped, ref)
	}
	got, err := w.Unwrap(context.Background(), wrapped, ref)
	if err != nil || len(got) != 32 || f.decryptRef != ref {
		t.Fatalf("unwrap = %d bytes, %v, decrypt key %q", len(got), err, f.decryptRef)
	}
}
