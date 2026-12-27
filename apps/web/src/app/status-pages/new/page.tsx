import Layout from "@/layout";
import CreateEditForm from "../components/create-edit-form";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

const NewStatusPageContent = () => {
  const { t } = useLocalizedTranslation();

  return (
    <Layout description={t("status_pages.messages.create_description")} parent={{ title: t("navigation.status_pages"), to: "/status-pages" }} pageName={t("status_pages.new_page_name")}>
      <div className="flex flex-col gap-4">
        <CreateEditForm mode="create" />
      </div>
    </Layout>
  );
};

export default NewStatusPageContent;
