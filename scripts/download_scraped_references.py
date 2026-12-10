import os
import urllib.request

ORIGINALS_DIR = os.path.join("gambar", "scraped_originals")
os.makedirs(ORIGINALS_DIR, exist_ok=True)

SCRAPED_TEST_ARTICLES = [
    {
        "id": "art_1a6bd5a425a9",
        "title": "Viral Mata Berdarah Akibat Abu Vulkanik, Ini Penjelasan Dokter",
        "url": "https://asset.kompas.com/crops/XElE2-uD6xa5X4q6s5Ddgh24Hw8=/102x90:1248x853/1200x675/filters:watermark(data/photo/2026/01/30/697c819f9c086.png,0,-0,1)/data/photo/2026/09/08/6a9fa8d22c69e.png",
        "filename": "kompas_abu_vulkanik_mata.png"
    },
    {
        "id": "art_bb7fc91937d0",
        "title": "Temuan Bakteri pada Makanan MBG, Ahli Gizi Bocorkan Langkah Menjaga Keamanannya",
        "url": "https://asset.kompas.com/crops/yMJQD2HcfBul8OJJSAs-ij8XoXY=/344x115:1221x700/1200x675/filters:watermark(data/photo/2026/01/30/697c819f9c086.png,0,-0,1)/data/photo/2026/08/13/6a7d71ec7278a.png",
        "filename": "kompas_bakteri_makanan_mbg.png"
    },
    {
        "id": "art_1e650c49f0a1",
        "title": "Tidak Selalu Menenangkan, Studi Menyingkap Sisi Gelap Mindfulness",
        "url": "https://akcdn.detik.net.id/community/media/visual/2026/09/14/ilustrasi-meditasi-1789357981129_169.jpeg?w=700&q=90",
        "filename": "detik_meditasi_mindfulness.jpg"
    },
    {
        "id": "art_91e89b686f27",
        "title": "Tanda-tanda Skin Barrier Rusak yang Perlu Diwaspadai",
        "url": "https://d1vbn70lmn1nqe.cloudfront.net/prod/wp-content/uploads/2026/09/14050109/Skincare-Perawatan-Tubuh-dan-Kecantikan.jpg-10.jpg",
        "filename": "halodoc_skin_barrier_rusak.jpg"
    },
    {
        "id": "art_fda3f335840c",
        "title": "Teknik Memijat Punggung saat Masuk Angin: Tubuh Langsung Lega Tanpa Obat!",
        "url": "https://d1vbn70lmn1nqe.cloudfront.net/prod/wp-content/uploads/2025/05/23025906/manfaat-pijat-oksitosin.jpg",
        "filename": "halodoc_pijat_punggung.jpg"
    }
]

def download_scraped_references():
    headers = {"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64)"}
    downloaded = []
    
    for item in SCRAPED_TEST_ARTICLES:
        dest_path = os.path.join(ORIGINALS_DIR, item["filename"])
        print(f"[Download Scraped Ref] Downloading {item['title'][:40]}... -> {dest_path}")
        try:
            req = urllib.request.Request(item["url"], headers=headers)
            with urllib.request.urlopen(req) as response, open(dest_path, "wb") as f_out:
                f_out.write(response.read())
            print(f" -> SUCCESS ({os.path.getsize(dest_path)} bytes)")
            downloaded.append({
                "title": item["title"],
                "scraped_path": dest_path
            })
        except Exception as e:
            print(f" -> FAILED: {e}")
            
    return downloaded

if __name__ == "__main__":
    download_scraped_references()
