package main

import (
 "bytes"
 "encoding/binary"
 "os"
 "path/filepath"
 "testing"
)

func writeTestKrokoContainer(t *testing.T, path string, free bool) {
 t.Helper()
 var content bytes.Buffer
 header:=[]byte(`{"free":true}`)
 if !free {header=[]byte(`{"free":false}`)}
 if err:=binary.Write(&content,binary.LittleEndian,uint32(len(header)));err!=nil{t.Fatal(err)}
 content.Write(header)
 for _,part:=range krokoModelParts {
  payload:=[]byte(part)
  if err:=binary.Write(&content,binary.LittleEndian,uint32(len(payload)));err!=nil{t.Fatal(err)}
  content.Write(payload)
 }
 if err:=os.WriteFile(path,content.Bytes(),0600);err!=nil{t.Fatal(err)}
}

func TestKrokoCommunityModelSelection(t *testing.T) {
 for _,id:=range []string{"64","128"} {
  model,err:=krokoModelForID(id)
  if err!=nil || model.ID!=id || len(model.SHA256)!=64 {t.Fatalf("model %q: %#v %v",id,model,err)}
 }
 if _,err:=krokoModelForID("pro");err==nil {t.Fatal("invalid model accepted")}
 if model,_:=krokoModelForID("");model.ID!="64" {t.Fatalf("unexpected default %q",model.ID)}
}

func TestKrokoCommunityContainer(t *testing.T) {
 root:=t.TempDir()
 archive:=filepath.Join(root,"test.data")
 dest:=filepath.Join(root,"parts")
 if err:=os.Mkdir(dest,0700);err!=nil{t.Fatal(err)}
 writeTestKrokoContainer(t,archive,true)
 if err:=unpackKrokoCommunity(archive,dest);err!=nil{t.Fatal(err)}
 for _,part:=range krokoModelParts {
  content,err:=os.ReadFile(filepath.Join(dest,part))
  if err!=nil || string(content)!=part {t.Fatalf("invalid extracted %s: %q %v",part,content,err)}
 }
}

func TestKrokoRejectsLicensedContainer(t *testing.T) {
 root:=t.TempDir()
 archive:=filepath.Join(root,"pro.data")
 writeTestKrokoContainer(t,archive,false)
 if err:=unpackKrokoCommunity(archive,root);err==nil {t.Fatal("licensed model should be rejected")}
}

func TestKrokoCacheNeedsAllPartsAndMarker(t *testing.T) {
 root:=t.TempDir()
 model,_:=krokoModelForID("64")
 if krokoCacheValid(root,model) {t.Fatal("empty cache accepted")}
 if err:=os.WriteFile(filepath.Join(root,".sha256"),[]byte(model.SHA256),0600);err!=nil{t.Fatal(err)}
 for _,part:=range krokoModelParts {
  if err:=os.WriteFile(filepath.Join(root,part),[]byte("test"),0600);err!=nil{t.Fatal(err)}
 }
 if !krokoCacheValid(root,model) {t.Fatal("valid cache rejected")}
 if err:=os.Remove(filepath.Join(root,"decoder.onnx"));err!=nil{t.Fatal(err)}
 if krokoCacheValid(root,model) {t.Fatal("incomplete cache accepted")}
}
