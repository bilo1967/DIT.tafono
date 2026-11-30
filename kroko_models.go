package main

import (
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "time"
)

// The Community .data files contain four sherpa-onnx components in order.
// Pro .data containers use a different licensed runtime and are not supported.
type krokoCommunityModel struct {
 ID string
 Filename string
 SHA256 string
}

var krokoCommunityModels = map[string]krokoCommunityModel{
 "64": {
  ID: "64",
  Filename: "Kroko-IT-Community-64-L-Streaming-001.data",
  SHA256: "e74cd91f89970639476353cfb7ba5044da10e36d8fb99c3a7a41c8b7c253726d",
 },
 "128": {
  ID: "128",
  Filename: "Kroko-IT-Community-128-L-Streaming-001.data",
  SHA256: "5ca623167ca622f2cf4b2f2eecf4442024f7a1ddf98555491424d51c9b5a18d5",
 },
}

var krokoModelParts = [...]string{"encoder.onnx", "decoder.onnx", "joiner.onnx", "tokens.txt"}

const krokoMaxArchiveBytes int64 = 512 << 20
const krokoMaxHeaderBytes uint32 = 1 << 20
const krokoMaxPartBytes uint32 = 350 << 20

func krokoModelForID(id string) (krokoCommunityModel, error) {
 if id == "" { id = "64" }
 model, ok := krokoCommunityModels[id]
 if !ok { return krokoCommunityModel{}, fmt.Errorf("unsupported Kroko model: %q",id) }
 return model,nil
}

func krokoCacheValid(dir string, model krokoCommunityModel) bool {
 marker, err := os.ReadFile(filepath.Join(dir, ".sha256"))
 if err != nil || strings.TrimSpace(string(marker)) != model.SHA256 { return false }
 for _, part := range krokoModelParts {
  stat, err := os.Stat(filepath.Join(dir, part))
  if err != nil || !stat.Mode().IsRegular() || stat.Size() == 0 { return false }
 }
 return true
}

// Decode a verified public .data file into a private temporary directory.
// Strict bounds prevent malformed containers from creating arbitrarily large files.
func unpackKrokoCommunity(archive, dest string) error {
 file, err := os.Open(archive)
 if err != nil { return err }
 defer file.Close()
 info, err := file.Stat()
 if err != nil { return err }
 if info.Size() < 8 || info.Size() > krokoMaxArchiveBytes { return errors.New("invalid Kroko archive size") }
 readLength := func() (uint32,error) {
  var size uint32
  err := binary.Read(file,binary.LittleEndian,&size)
  return size,err
 }
 headerLength,err:=readLength()
 if err!=nil {return err}
 if headerLength == 0 || headerLength > krokoMaxHeaderBytes {return errors.New("invalid Kroko header")}
 headerData:=make([]byte,headerLength)
 if _,err=io.ReadFull(file,headerData);err!=nil{return err}
 var header struct {Free bool `json:"free"`}
 if err=json.Unmarshal(headerData,&header);err!=nil{return err}
 if !header.Free{return errors.New("not a public Kroko Community model")}
 for _,part:=range krokoModelParts {
  count,err:=readLength()
  if err!=nil{return err}
  if count==0 || count>krokoMaxPartBytes {return fmt.Errorf("invalid size for %s",part)}
  target,err:=os.OpenFile(filepath.Join(dest,part),os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
  if err!=nil{return err}
  written,copyErr:=io.CopyN(target,file,int64(count))
  closeErr:=target.Close()
  if copyErr!=nil{return copyErr}
  if closeErr!=nil{return closeErr}
  if written!=int64(count){return io.ErrUnexpectedEOF}
 }
 remaining:=make([]byte,1)
 if n,_:=file.Read(remaining);n!=0{return errors.New("unexpected data after the Kroko model")}
 return nil
}

func krokoDownloadAndPrepare(baseDir string, model krokoCommunityModel, progress func(string,int64)) (string,error) {
 dir:=filepath.Join(baseDir,"models","kroko-it","community-"+model.ID)
 if krokoCacheValid(dir,model) {return dir,nil}
 parent:=filepath.Dir(dir)
 if err:=os.MkdirAll(parent,0700);err!=nil{return "",err}
 stage,err:=os.MkdirTemp(parent,".kroko-"+model.ID+"-*")
 if err!=nil{return "",err}
 defer os.RemoveAll(stage)
 archive:=filepath.Join(stage,"model.data")
 url:="https://huggingface.co/Banafo/Kroko-ASR/resolve/main/"+model.Filename
 if progress!=nil{progress("start",0)}
 client:=&http.Client{Timeout:15*time.Minute}
 response,err:=client.Get(url)
 if err!=nil{return "",fmt.Errorf("download Kroko: %w",err)}
 defer response.Body.Close()
 if response.StatusCode!=http.StatusOK{return "",fmt.Errorf("download Kroko: HTTP %d",response.StatusCode)}
 out,err:=os.OpenFile(archive,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
 if err!=nil{return "",err}
 hash:=sha256.New()
 count:=int64(0)
 lastProgress:=time.Now()
 buf:=make([]byte,128*1024)
 var copyErr error
 for {
  n,readErr:=response.Body.Read(buf)
  if n>0 {
   count+=int64(n)
   if count>krokoMaxArchiveBytes {copyErr=errors.New("Kroko archive exceeds the size limit");break}
   if _,copyErr=out.Write(buf[:n]);copyErr!=nil{break}
   if _,copyErr=hash.Write(buf[:n]);copyErr!=nil{break}
   if progress!=nil && time.Since(lastProgress)>=time.Second {progress("progress",count);lastProgress=time.Now()}
  }
  if readErr==io.EOF{break}
  if readErr!=nil{copyErr=readErr;break}
 }
 closeErr:=out.Close()
 if copyErr!=nil{return "",copyErr}
 if closeErr!=nil{return "",closeErr}
 if progress!=nil{progress("progress",count)}
 if actual:=hex.EncodeToString(hash.Sum(nil));actual!=model.SHA256 {
  return "",fmt.Errorf("Kroko model SHA-256 mismatch: %s",actual)
 }
 if err:=unpackKrokoCommunity(archive,stage);err!=nil{return "",err}
 if err:=os.WriteFile(filepath.Join(stage,".sha256"),[]byte(model.SHA256+"\n"),0600);err!=nil{return "",err}
 // Do not retain the downloaded container (about 156 MB) in the cache.
 if err:=os.Remove(archive);err!=nil{return "",err}
 // An invalid/incomplete previous cache can be replaced. No running recognizer
 // accesses this model directory while the stream handler is active.
 if !krokoCacheValid(dir,model) {
  if err:=os.RemoveAll(dir);err!=nil{return "",err}
  if err:=os.Rename(stage,dir);err!=nil{return "",err}
 }
 if progress!=nil{progress("complete",count)}
 return dir,nil
}
