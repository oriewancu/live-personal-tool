Listing Folder:
1. android: resource for mobile application use flutter
2. web: resource for web application 
    2a. api: use Go + Gin
    2b. client: use Extjs (sencha)
    2c. database: store data use SQLite for web application (init and testing)

In this laptop ready for development
flutter: installed
android-sdk: installed
sencha cmd: installed
sencha sdk location: /home/me/LexarStorage/Projects/Extjs/sdk/ext-7.0.0

# Project Name: Live Personal Tool
# Main Module: 
- **Fit Track**
- **Vehicle Maintenance**
- **Credit Loan Monitor**
# Features:
- Sync data using google drive
- Profile Settings (Photo, Name, Date of Birth, Address, Email)
- Backup to local (just available in web)
- Restore data (just available in web)

# Implementasi Web

Web terdiri dari client ExtJS 7 Classic, API Go dengan Gin, dan penyimpanan
SQLite. API menggunakan prefix `/api/v1`; saat server berjalan, server juga
menyajikan client, resource statis, dan ExtJS SDK. Skema database dan data awal
berada di `web/database/schema.sql` dan `web/database/seed.sql`. Detail untuk
menjalankan aplikasi dan konfigurasi environment variable ada di
`web/README.md`.

Data bisnis menyimpan metadata perubahan untuk sinkronisasi, termasuk status
pending/conflict dan penanda penghapusan. Database diinisialisasi saat server
dijalankan, dengan migrasi untuk perubahan skema yang sudah ada.

## Overview

Halaman Overview menampilkan berat badan terkini dan aktivitas mingguan,
pengeluaran perawatan kendaraan bulan ini, serta total pokok pinjaman yang
belum lunas. Halaman ini juga menampilkan hingga lima perawatan terbaru,
pembayaran pinjaman terbaru, dan pintasan untuk mencatat progress fit,
perawatan, atau pembayaran.

## Fit Track

- Menyimpan satu pengukuran awal dan catatan progress berdasarkan tanggal.
  Pengukuran mencakup berat dan tinggi; lingkar pinggang, lingkar leher, detak
  jantung istirahat, serta catatan dapat diisi sebagai data tambahan.
- Menyediakan riwayat pengukuran yang dapat dicari dan diurutkan, serta
  pencatatan aktivitas dengan tanggal, jenis aktivitas, durasi, jarak, kalori,
  perceived effort, dan catatan. Jenis aktivitas dikelola melalui master
  aktivitas.
- Menampilkan ringkasan pengukuran terkini, BMI dan rentang BMI panduan
  berdasarkan usia, serta ringkasan durasi/jumlah aktivitas mingguan.
- Menyediakan grafik progress berat atau BMI dengan pilihan periode.

## Vehicle Maintenance

- Master kendaraan menyimpan nama, pelat nomor, tipe kendaraan (motor atau
  mobil), dan lokasi. Master kategori perawatan menyimpan nama, interval bulan,
  dan interval odometer.
- Catatan perawatan menyimpan kendaraan, kategori, nama perawatan, tanggal,
  odometer, target tanggal dan odometer, catatan, daftar suku cadang, biaya
  jasa, serta gambar dokumentasi. Target tanggal dan odometer dapat dihitung
  dari interval kategori ketika data perawatan dibuat; nilainya dapat diedit.
- Halaman daftar menampilkan biaya total perawatan, termasuk suku cadang dan
  jasa, serta mendukung pencarian dan filter. Ringkasan dashboard menyediakan
  pengeluaran menurut periode bulan/tahun dan kendaraan.
- Data kendaraan, kategori, dan catatan perawatan dapat dikelola dari client.

## Credit Loan Monitor

- Master sumber pinjaman menyimpan nama, alamat, dan status aktif. Sumber yang
  sudah dipakai pinjaman tidak dapat dihapus; statusnya dapat dinonaktifkan.
- Form pinjaman menyimpan sumber, program, marketer, pokok, tenor, tanggal
  mulai, tipe bunga flat/float, dan suku bunga bulanan. Client dapat
  menyimulasikan jadwal angsuran sebelum menyimpan pinjaman.
- Daftar pinjaman menampilkan pokok dan jumlah angsuran, progress pembayaran,
  sisa angsuran, tunggakan, serta saldo tersedia. Pengguna dapat mencatat
  pembayaran untuk angsuran, menggunakan saldo tersedia, dan mengelola riwayat
  pembayaran. Kelebihan pembayaran menjadi saldo pinjaman untuk pembayaran
  berikutnya.
- Dashboard menyediakan total pokok pinjaman dan pembayaran terbaru.

## Profil, Backup, dan Sinkronisasi

- Profil menyimpan nama, tanggal lahir, alamat, email, dan foto. Foto profil
  diunggah ke penyimpanan media server.
- Backup mengunduh arsip ZIP database dan gambar yang diunggah. Restore
  mengganti database dan gambar lokal dengan isi arsip; kredensial Google Drive
  tidak disertakan dalam backup.
- Sinkronisasi Google Drive menggunakan OAuth dan scope `drive.file`. Client
  menampilkan status koneksi, jumlah perubahan pending dan konflik, serta
  waktu sinkronisasi terakhir. Konflik dapat ditinjau dan diselesaikan dengan
  memilih versi Drive, mempertahankan versi lokal, atau mengirim hasil merge
  manual.
