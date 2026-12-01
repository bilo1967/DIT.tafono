package config

import (
 "errors"
 "os"
 "path/filepath"
 "strings"
)

// Local key is kept outside preferences.json, which is routinely shared in bug reports.
func krokoProKeyPath() (string,error) {
 p,err:=Path("preferences.json")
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
// ReadKrokoProKey loads the local license key for the runtime.
func ReadKrokoProKey() (string,error) {
 path,err:=krokoProKeyPath();if err!=nil{return "",err}
 b,err:=os.ReadFile(path);if err!=nil{return "",errors.New("enter the Kroko Pro key in Settings")}
 key:=strings.TrimSpace(string(b))
 if len(key)!=64{return "",errors.New("invalid Kroko Pro key")}
 return key,nil
}
