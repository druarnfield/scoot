use calamine::{open_workbook, DataRef, Reader, Xlsx};
use std::time::Instant;
fn main() {
    let p = std::env::args().nth(1).unwrap();
    let t = Instant::now();
    let mut wb: Xlsx<_> = open_workbook(&p).unwrap();
    let opened = t.elapsed();
    let name = wb.sheet_names()[0].clone();
    let mut r = wb.worksheet_cells_reader(&name).unwrap();
    let (mut n, mut b) = (0u64, 0u64);
    while let Some(c) = r.next_cell().unwrap() {
        match c.get_value() {
            DataRef::Empty => continue,
            DataRef::SharedString(s) => b += s.len() as u64,
            _ => {}
        }
        n += 1;
    }
    let e = t.elapsed().as_secs_f64();
    let s = std::fs::read_to_string("/proc/self/status").unwrap();
    let hwm = s.lines().find(|l| l.starts_with("VmHWM")).unwrap().to_string();
    println!("calamine {:.2} s (open and strings {:.2}) {:.2} M cells/s {} cells {} {}", e, opened.as_secs_f64(), n as f64 / e / 1e6, n, b, hwm);
}
