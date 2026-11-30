package main

import (
 "errors"
 "os"
 "path/filepath"
 "strconv"
 "strings"
)

// Local key is kept outside preferences.json, which is routinely shared in bug reports.
func krokoProKeyPath() (string,error) {
 p,err:=configPath("preferences.json")
 if err!=nil{return "",err}
 return filepath.Join(filepath.Dir(p),"kroko-pro.key"),nil
}
func (*ConfigService) HasProKey() (bool,error) {
 path,err:=krokoProKeyPath();if err!=nil{return false,err}
 raw,err:=os.ReadFile(path)
 if errors.Is(err,os.ErrNotExist){return false,nil}
 return len(strings.TrimSpace(string(raw)))==64,err
}
func (*ConfigService) SaveProKey(key string) error {
 key=strings.TrimSpace(key)
 if key=="" {return nil} // Blank field means keep existing key.
 if len(key)!=64{return errors.New("the Kroko Pro key must contain 64 characters")}
 for _,r:=range key{if !(r>='a'&&r<='z'||r>='A'&&r<='Z'||r>='0'&&r<='9'){return errors.New("invalid Kroko Pro key")}}
 path,err:=krokoProKeyPath();if err!=nil{return err}
 if err:=os.MkdirAll(filepath.Dir(path),0700);err!=nil{return err}
 return os.WriteFile(path,[]byte(key),0600)
}
func readKrokoProKey() (string,error) {
 path,err:=krokoProKeyPath();if err!=nil{return "",err}
 b,err:=os.ReadFile(path);if err!=nil{return "",errors.New("enter the Kroko Pro key in Settings")}
 key:=strings.TrimSpace(string(b))
 if len(key)!=64{return "",errors.New("invalid Kroko Pro key")}
 return key,nil
}

// krokoProEndpointArgs maps the same endpoint detection settings used by the
// Community recognizer to the flags supported by Kroko's local Pro server.
func krokoProEndpointArgs(cfg KrokoConfig) []string {
 number:=func(v float32) string {return strconv.FormatFloat(float64(v),'f',-1,32)}
 return []string{
  "--enable-endpoint=true",
  "--rule1-min-trailing-silence="+number(cfg.Rule1MinTrailingSilence),
  "--rule2-min-trailing-silence="+number(cfg.Rule2MinTrailingSilence),
  "--rule3-min-utterance-length="+number(cfg.Rule3MinUtteranceLength),
 }
}
