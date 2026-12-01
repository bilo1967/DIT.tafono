package kroko

import (
 "reflect"
 "testing"
)

func TestKrokoProEndpointArgsDefaults(t *testing.T) {
 args:=krokoProEndpointArgs(defaultKrokoConfig())
 expected:=[]string{
  "--enable-endpoint=true",
  "--rule1-min-trailing-silence=0.25",
  "--rule2-min-trailing-silence=0.125",
  "--rule3-min-utterance-length=10",
 }
 if !reflect.DeepEqual(args,expected){t.Fatalf("got %v; want %v",args,expected)}
}

func TestKrokoProEndpointArgsCustom(t *testing.T) {
 cfg:=KrokoConfig{Rule1MinTrailingSilence:0.4,Rule2MinTrailingSilence:0.2,Rule3MinUtteranceLength:15}
 if err:=cfg.validate();err!=nil{t.Fatal(err)}
 args:=krokoProEndpointArgs(cfg)
 expected:=[]string{
  "--enable-endpoint=true",
  "--rule1-min-trailing-silence=0.4",
  "--rule2-min-trailing-silence=0.2",
  "--rule3-min-utterance-length=15",
 }
 if !reflect.DeepEqual(args,expected){t.Fatalf("got %v; want %v",args,expected)}
}
