package evaluate

import "errors"

// ErrParseNaokifile marks a NAOKIFILE parse failure from the evaluate pipeline.
var ErrParseNaokifile = errors.New("parse naokifile")

// ErrBuildImage marks an image build/verify failure from the evaluate pipeline.
var ErrBuildImage = errors.New("build image")
