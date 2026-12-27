#include "XlsxFile.h"
#include "XlsxSheet.h"
#include <chrono>
#include <cstdio>
#include <sys/resource.h>
int main(int c,char**v){auto t=std::chrono::steady_clock::now();XlsxFile f(v[1]);f.mParallelStrings=atoi(v[3])>0;f.parseSharedStrings();XlsxSheet s=f.getSheet(1);bool ok=s.interleaved(0,0,atoi(v[2]));f.finalize();
double e=std::chrono::duration<double>(std::chrono::steady_clock::now()-t).count();size_t n=0;for(auto&th:s.mCells)for(auto&b:th)n+=b.size();rusage r;getrusage(RUSAGE_SELF,&r);
printf("sheetreader threads=%s sst=%s ok=%d %.2f s %.2f M cells/s %zu cells %ld MB\n",v[2],v[3],ok,e,n/e/1e6,n,r.ru_maxrss/1024);}
