package kroko

import "strconv"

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
