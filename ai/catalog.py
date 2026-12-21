"""Import authorized snapshots. No network access or guessing missing measurements."""
from pipeline.catalog_pipeline.normalize import Item, check, to_cm
from .schemas import Document, Product, Store


def integer(value):
    if isinstance(value,bool) or not str(value).strip().isdigit():
        raise ValueError("expected_integer")
    return int(value)


def product_document(source: Store, row: dict) -> Document:
    if row.get("store",source) != source:
        raise ValueError("wrong_store")
    external_id = row["external_id"]
    if type(external_id) not in (str,int) or not str(external_id).strip():
        raise ValueError("missing_id")
    dims = {key:to_cm(integer(row[key]), "cm") for key in ("width_cm","depth_cm","height_cm")}
    item = check(Item(store=source,external_id=str(external_id).strip(),name=row["name"],
                      price_kzt=integer(row["price_kzt"]),category=row["category"],
                      url=row["url"],scraped_at=row.get("collected_at") or row.get("scraped_at"),**dims))
    images = row.get("image_urls") or []
    product = Product(
        id=f"{source}:{item.external_id}",external_id=item.external_id,source=source,
        category=item.category,name=item.name,price_kzt=item.price_kzt,url=item.url,
        width=item.width_cm/100,depth=item.depth_cm/100,height=item.height_cm/100,
        material=row.get("material") or None,color=row.get("color") or None,
        subcategory=row.get("subcategory") or row.get("source_category") or None,
        style=row.get("style") or None,description=row.get("description") or None,
        image_url=row.get("image_url") or (images[0] if images else None),
        available=None if row.get("available") in (None,"") else row["available"],
        collected_at=item.scraped_at)
    text = " ".join(filter(None,[product.category,product.name,product.subcategory,
                                 product.color,product.material,product.style,product.description]))
    return Document(source=source,source_id=product.external_id,collection="catalog",
                    text=text[:1500],metadata=product.model_dump(mode="json"))
