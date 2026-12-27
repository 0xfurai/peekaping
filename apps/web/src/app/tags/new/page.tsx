import Layout from "@/layout";
import TagForm from "../components/tag-form";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

const NewTag = () => {
  const { t } = useLocalizedTranslation();

  return (
    <Layout description={t("tags.messages.create_description")} parent={{ title: t("navigation.tags"), to: "/tags" }} pageName={t("tags.new_page_name")}>
      <div className="flex flex-col gap-4">

        <TagForm mode="create" />
      </div>
    </Layout>
  );
};

export default NewTag;
